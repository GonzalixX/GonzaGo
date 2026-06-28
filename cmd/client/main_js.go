//go:build js

// client (WASM): GonzaGo running in the browser.
package main

import (
	"syscall/js"

	"fyne.io/fyne/v2/app"
	"github.com/gonzabobillo/gonzago/internal/ui"
)

func main() {
	loc := js.Global().Get("location")
	proto := "wss"
	if loc.Get("protocol").String() == "http:" {
		proto = "ws"
	}
	serverURL := proto + "://" + loc.Get("host").String() + "/ws"

	// Auth credentials are set on window.__gonzaAuth by the HTML login form
	// before the WASM module is initialised.
	jwt, userID, userName := "", "", ""
	if auth := js.Global().Get("__gonzaAuth"); auth.Truthy() {
		jwt = auth.Get("jwt").String()
		userID = auth.Get("userID").String()
		userName = auth.Get("userName").String()
	}

	a := app.NewWithID("com.gonzabobillo.gonzago")
	a.Settings().SetTheme(ui.GonzaTheme)
	a.SetIcon(resourceIconPng)
	ui.NewApp(a, serverURL, jwt, userID, userName).Run()
}
