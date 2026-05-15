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
}

// NewApp creates the main window and shows the main menu.
func NewApp(a fyne.App, serverURL string) *App {
	win := a.NewWindow("GonzaGo")
	win.Resize(fyne.NewSize(960, 760))
	win.SetMaster()

	app := &App{fyneApp: a, win: win, ServerURL: serverURL}
	app.ShowMenu()
	return app
}

// Run starts the fyne event loop (blocks until the window is closed).
func (a *App) Run() {
	a.win.ShowAndRun()
}

func (a *App) setContent(obj fyne.CanvasObject) {
	a.win.SetContent(obj)
}
