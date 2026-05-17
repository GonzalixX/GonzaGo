// Package ui provides the fyne-based GUI for GonzaGo.
package ui

import (
	"fyne.io/fyne/v2"
)

// App wraps the fyne application, main window, and navigation logic.
type App struct {
	fyneApp   fyne.App
	win       fyne.Window
	ServerURL string // WebSocket signaling server URL
	JWT       string // set after successful login
	UserID    string // set after successful login
	UserName  string // set after successful login
}

// NewApp creates the main window. If resetToken is non-empty (WASM reset-password flow),
// shows the reset-password screen; otherwise shows the login screen.
func NewApp(a fyne.App, serverURL, resetToken string) *App {
	win := a.NewWindow("GonzaGo")
	win.Resize(fyne.NewSize(960, 760))
	win.SetMaster()

	app := &App{fyneApp: a, win: win, ServerURL: serverURL}
	if resetToken != "" {
		app.ShowResetPassword(resetToken)
	} else {
		app.ShowLogin()
	}
	return app
}

// Run starts the fyne event loop (blocks until the window is closed).
func (a *App) Run() {
	a.win.ShowAndRun()
}

func (a *App) setContent(obj fyne.CanvasObject) {
	a.win.SetContent(obj)
}
