//go:build js

// client (WASM): GonzaGo running in the browser.
package main

import (
	"net/url"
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

	var resetToken string
	if loc.Get("pathname").String() == "/reset-password" {
		search := loc.Get("search").String()
		if len(search) > 1 {
			q, _ := url.ParseQuery(search[1:]) // strip leading "?"
			resetToken = q.Get("token")
		}
	}

	a := app.NewWithID("com.gonzabobillo.gonzago")
	a.Settings().SetTheme(ui.GonzaTheme)
	a.SetIcon(resourceIconPng)
	ui.NewApp(a, serverURL, resetToken).Run()
}
