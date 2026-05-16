// server: servidor de señalización WebSocket para GonzaGo.
// Uso: go run ./cmd/server [puerto]
// Configuración: PORT env var o .env file (ver .env.example). Por defecto: 8080
// WEB_DIR: directorio con los ficheros estáticos WASM. Por defecto: ./web
package main

import (
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/gonzabobillo/gonzago/internal/server"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	webDir := os.Getenv("WEB_DIR")
	if webDir == "" {
		webDir = "./web"
	}

	hub := server.NewHub()

	http.HandleFunc("/ws", hub.ServeWS)
	http.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintln(w, "ok")
	})
	http.Handle("/", http.FileServer(http.Dir(webDir)))

	addr := ":" + port
	log.Printf("GonzaGo server escuchando en %s (web: %s)", addr, webDir)
	if err := http.ListenAndServe(addr, nil); err != nil {
		log.Fatalf("ListenAndServe: %v", err)
	}
}
