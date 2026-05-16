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

	a := app.NewWithID("com.gonzabobillo.gonzago")
	a.SetIcon(resourceIconPng)
	ui.NewApp(a, serverURL).Run()
}
