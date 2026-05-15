// client: GonzaGo fyne desktop application.
// Usage: go run ./cmd/client [server-url]
// Default server URL: ws://localhost:8080/ws (overridable via SERVER_URL env var)
package main

import (
	"os"

	"fyne.io/fyne/v2/app"
	"github.com/gonzabobillo/gonzago/internal/ui"
)

func main() {
	serverURL := os.Getenv("SERVER_URL")
	if serverURL == "" && len(os.Args) > 1 {
		serverURL = os.Args[1]
	}
	if serverURL == "" {
		serverURL = "ws://localhost:8080/ws"
	}

	a := app.NewWithID("com.gonzabobillo.gonzago")
	a.SetIcon(resourceIconPng)
	ui.NewApp(a, serverURL).Run()
}
