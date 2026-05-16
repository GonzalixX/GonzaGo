package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"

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
	if pid := os.Getenv("STACK_PROJECT_ID"); pid != "" {
		authClient = auth.New(
			envOrDefault("STACK_AUTH_API_URL", "https://api.stack-auth.com"),
			pid,
			os.Getenv("STACK_SECRET_KEY"),
		)
		log.Println("auth configured")
	} else {
		log.Println("STACK_PROJECT_ID not set — running without auth")
	}

	hub := server.NewHub(database, authClient)

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", hub.ServeWS)
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintln(w, "ok")
	})

	if authClient != nil && database != nil {
		mux.HandleFunc("/api/auth/register", makeRegisterHandler(authClient, database))
		mux.HandleFunc("/api/auth/login", makeLoginHandler(authClient, database))
	}
	if database != nil {
		mux.HandleFunc("/api/stats", makeStatsHandler(database))
	}

	mux.Handle("/", http.FileServer(http.Dir(webDir)))

	addr := ":" + port
	log.Printf("GonzaGo server listening on %s (web: %s)", addr, webDir)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("ListenAndServe: %v", err)
	}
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
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Email == "" || req.Password == "" || req.Name == "" {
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
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Email == "" || req.Password == "" {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		userID, token, err := a.Login(req.Email, req.Password)
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnauthorized)
			return
		}
		_, email, displayName, valErr := a.ValidateToken(token)
		if valErr == nil {
			database.UpsertUser(userID, displayName, email)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(authAPIResponse{UserID: userID, Name: displayName, Token: token})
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

// bearerToken extracts the token from "Authorization: Bearer <token>".
func bearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		return ""
	}
	return h[7:]
}
