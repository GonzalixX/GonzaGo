// server: servidor de señalización WebSocket para GonzaGo.
// Uso: go run ./cmd/server [puerto]
// Variable de entorno PORT sobreescribe el puerto (por defecto 8080).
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

	hub := server.NewHub()

	http.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintln(w, "GonzaGo WebRTC Signaling Server")
	})
	http.HandleFunc("/ws", hub.ServeWS)
	http.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintln(w, "ok")
	})

	addr := ":" + port
	log.Printf("GonzaGo signaling server escuchando en %s", addr)
	if err := http.ListenAndServe(addr, nil); err != nil {
		log.Fatalf("ListenAndServe: %v", err)
	}
}
