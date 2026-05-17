package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

// ShowForgotPassword renders the "forgot password" screen.
// On success it replaces the screen with a static confirmation message.
func (a *App) ShowForgotPassword() {
	title := widget.NewLabelWithStyle("Reset Password", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})

	emailEntry := widget.NewEntry()
	emailEntry.SetPlaceHolder("Email")

	errorLbl := widget.NewLabel("")
	errorLbl.Hide()

	spinner := widget.NewProgressBarInfinite()
	spinner.Hide()

	var sendBtn *widget.Button
	sendBtn = widget.NewButton("Send reset email", func() {
		email := emailEntry.Text
		errorLbl.Hide()
		sendBtn.Disable()
		spinner.Show()
		go func() {
			base := apiBaseURL(a.ServerURL)
			err := apiForgotPassword(base, email)
			fyne.Do(func() {
				spinner.Hide()
				sendBtn.Enable()
				if err != nil {
					errorLbl.SetText(err.Error())
					errorLbl.Show()
					return
				}
				msg := widget.NewLabelWithStyle(
					"Check your email — click the link to set a new password.",
					fyne.TextAlignCenter, fyne.TextStyle{},
				)
				backBtn := widget.NewButton("< Back to Login", func() { a.ShowLogin() })
				a.setContent(container.NewCenter(container.NewVBox(
					widget.NewLabelWithStyle("Email sent", fyne.TextAlignCenter, fyne.TextStyle{Bold: true}),
					msg,
					widget.NewSeparator(),
					backBtn,
				)))
			})
		}()
	})
	sendBtn.Importance = widget.HighImportance

	backBtn := widget.NewButton("< Back to Login", func() {
		a.ShowLogin()
	})

	content := container.NewCenter(container.NewVBox(
		title,
		widget.NewSeparator(),
		emailEntry,
		errorLbl,
		spinner,
		sendBtn,
		widget.NewSeparator(),
		backBtn,
	))

	a.setContent(content)
}
