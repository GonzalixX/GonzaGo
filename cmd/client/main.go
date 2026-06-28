//go:build !js

// client: GonzaGo fyne desktop application.
// Usage: go run ./cmd/client [server-url]
// Configuration: SERVER_URL env var, or .env file in project root (see .env.example)
package main

import (
	"os"

	"fyne.io/fyne/v2/app"
	"github.com/gonzabobillo/gonzago/internal/ui"
	"github.com/joho/godotenv"
)

func init() {
	// Load .env if it exists (don't fail if missing)
	_ = godotenv.Load()
}

func main() {
	serverURL := os.Getenv("SERVER_URL")
	if serverURL == "" && len(os.Args) > 1 {
		serverURL = os.Args[1]
	}
	if serverURL == "" {
		serverURL = "wss://gonzago.onrender.com/ws"
	}

	a := app.NewWithID("com.gonzabobillo.gonzago")
	a.Settings().SetTheme(ui.GonzaTheme)
	a.SetIcon(resourceIconPng)
	ui.NewApp(a, serverURL, "", "", "").Run()
}
