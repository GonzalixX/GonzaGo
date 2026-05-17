package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

// ShowResetPassword renders the "set new password" screen.
// token comes from the ?token= query param in the reset email link (WASM only).
func (a *App) ShowResetPassword(token string) {
	title := widget.NewLabelWithStyle("Set New Password", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})

	passwordEntry := widget.NewPasswordEntry()
	passwordEntry.SetPlaceHolder("New password (min 8 chars)")

	errorLbl := widget.NewLabel("")
	errorLbl.Hide()

	spinner := widget.NewProgressBarInfinite()
	spinner.Hide()

	var submitBtn *widget.Button
	submitBtn = widget.NewButton("Set new password", func() {
		newPassword := passwordEntry.Text
		errorLbl.Hide()
		submitBtn.Disable()
		spinner.Show()
		go func() {
			base := apiBaseURL(a.ServerURL)
			err := apiResetPassword(base, token, newPassword)
			fyne.Do(func() {
				spinner.Hide()
				submitBtn.Enable()
				if err != nil {
					errorLbl.SetText(err.Error())
					errorLbl.Show()
					return
				}
				msg := widget.NewLabelWithStyle(
					"Password updated. Please log in.",
					fyne.TextAlignCenter, fyne.TextStyle{},
				)
				loginBtn := widget.NewButton("Go to Login", func() { a.ShowLogin() })
				loginBtn.Importance = widget.HighImportance
				a.setContent(container.NewCenter(container.NewVBox(
					widget.NewLabelWithStyle("Done!", fyne.TextAlignCenter, fyne.TextStyle{Bold: true}),
					msg,
					widget.NewSeparator(),
					loginBtn,
				)))
			})
		}()
	})
	submitBtn.Importance = widget.HighImportance

	content := container.NewCenter(container.NewVBox(
		title,
		widget.NewSeparator(),
		passwordEntry,
		errorLbl,
		spinner,
		submitBtn,
	))

	a.setContent(content)
}
