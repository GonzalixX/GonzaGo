package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/gonzabobillo/gonzago/internal/auth"
	"github.com/gonzabobillo/gonzago/internal/db"
	"github.com/gonzabobillo/gonzago/internal/server"
	"github.com/joho/godotenv"
)

func main() {
	_ = godotenv.Load()

	port := envOrDefault("PORT", "8080")
	webDir := envOrDefault("WEB_DIR", "./web")

	var database *db.DB
	if dsn := os.Getenv("DATABASE_URL"); dsn != "" {
		var err error
		database, err = db.Open(dsn)
		if err != nil {
			log.Fatalf("db: %v", err)
		}
		log.Println("database connected")
	} else {
		log.Println("DATABASE_URL not set — running without persistence")
	}

	var authClient *auth.Client
	if authURL := os.Getenv("NEON_AUTH_URL"); authURL != "" {
		authClient = auth.New(authURL)
		log.Println("auth configured")
	} else {
		log.Println("NEON_AUTH_URL not set — running without auth")
	}

	publicURL := envOrDefault("PUBLIC_URL", "https://gonzago.onrender.com")

	hub := server.NewHub(database, authClient != nil && database != nil)

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", hub.ServeWS)
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintln(w, "ok")
	})

	if authClient != nil && database != nil {
		mux.HandleFunc("/api/auth/register", makeRegisterHandler(authClient, database))
		mux.HandleFunc("/api/auth/login", makeLoginHandler(authClient, database))
		mux.HandleFunc("/api/auth/forgot-password", makeForgotPasswordHandler(authClient, publicURL))
		mux.HandleFunc("/api/auth/reset-password", makeResetPasswordHandler(authClient))
	}
	if database != nil {
		mux.HandleFunc("/api/stats", makeStatsHandler(database))
		mux.HandleFunc("/api/stats/rankings", makeRankingsHandler(database))
	}

	// Serve index.html for the reset-password SPA route so the HTML form
	// can read the ?token= query param and handle the flow natively.
	mux.HandleFunc("/reset-password", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, filepath.Join(webDir, "index.html"))
	})
	mux.Handle("/", noCacheHeader(http.FileServer(http.Dir(webDir))))

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	log.Printf("GonzaGo server listening on %s (web: %s)", srv.Addr, webDir)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("ListenAndServe: %v", err)
	}
}

// noCacheHeader forces browsers to revalidate static assets (index.html,
// gonzago.wasm, wasm_exec.js) with the server on every load instead of
// trusting a local heuristic cache — otherwise a new deploy's WASM binary
// can silently keep being served from a stale browser cache. http.FileServer
// still handles conditional GETs (ETag/If-Modified-Since) underneath, so an
// unchanged file still gets a cheap 304 rather than a full re-download.
func noCacheHeader(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		h.ServeHTTP(w, r)
	})
}

// decodeJSON decodes a small JSON request body; auth forms are far below 64 KB.
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) error {
	return json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(v)
}

func envOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

type registerRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Name     string `json:"name"`
}

type authAPIResponse struct {
	UserID string `json:"user_id"`
	Name   string `json:"name"`
	Token  string `json:"token"`
}

func makeRegisterHandler(a *auth.Client, database *db.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req registerRequest
		if err := decodeJSON(w, r, &req); err != nil || req.Email == "" || req.Password == "" || req.Name == "" {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		userID, token, err := a.Register(req.Email, req.Password, req.Name)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := database.UpsertUser(userID, req.Name, req.Email); err != nil {
			log.Printf("register: upsert user: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(authAPIResponse{UserID: userID, Name: req.Name, Token: token})
	}
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func makeLoginHandler(a *auth.Client, database *db.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req loginRequest
		if err := decodeJSON(w, r, &req); err != nil || req.Email == "" || req.Password == "" {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		userID, name, token, err := a.Login(req.Email, req.Password)
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnauthorized)
			return
		}
		if err := database.UpsertUser(userID, name, req.Email); err != nil {
			log.Printf("login: upsert user: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(authAPIResponse{UserID: userID, Name: name, Token: token})
	}
}

func makeForgotPasswordHandler(a *auth.Client, publicURL string) http.HandlerFunc {
	redirectTo := publicURL + "/reset-password"
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Email string `json:"email"`
		}
		if err := decodeJSON(w, r, &req); err != nil || req.Email == "" {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		if err := a.ForgotPassword(req.Email, redirectTo); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"message": "email sent"})
	}
}

func makeResetPasswordHandler(a *auth.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Token       string `json:"token"`
			NewPassword string `json:"new_password"`
		}
		if err := decodeJSON(w, r, &req); err != nil || req.Token == "" || req.NewPassword == "" {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		if err := a.ResetPassword(req.Token, req.NewPassword); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"message": "password reset"})
	}
}

func makeRankingsHandler(database *db.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")

		type response struct {
			TopWinners  []db.TopWinner      `json:"top_winners"`
			MyOpponents []db.OpponentRecord `json:"my_opponents"`
		}

		winners, err := database.GetTopWinners(10)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if winners == nil {
			winners = []db.TopWinner{}
		}

		var opponents []db.OpponentRecord
		if uid := r.URL.Query().Get("userID"); uid != "" {
			opponents, err = database.GetMyOpponents(uid, 10)
			if err != nil {
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}
		}
		if opponents == nil {
			opponents = []db.OpponentRecord{}
		}

		json.NewEncoder(w).Encode(response{TopWinners: winners, MyOpponents: opponents})
	}
}

func makeStatsHandler(database *db.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		stats, err := database.GetStats()
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(stats)
	}
}
