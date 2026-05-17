package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

// ShowLogin renders the login screen.
func (a *App) ShowLogin() {
	title := widget.NewLabelWithStyle("GonzaGo", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})

	emailEntry := widget.NewEntry()
	emailEntry.SetPlaceHolder("Email")

	passwordEntry := widget.NewPasswordEntry()
	passwordEntry.SetPlaceHolder("Password")

	errorLbl := widget.NewLabel("")
	errorLbl.Hide()

	spinner := widget.NewProgressBarInfinite()
	spinner.Hide()

	var loginBtn *widget.Button
	loginBtn = widget.NewButton("Login", func() {
		email := emailEntry.Text
		password := passwordEntry.Text
		errorLbl.Hide()
		loginBtn.Disable()
		spinner.Show()
		go func() {
			base := apiBaseURL(a.ServerURL)
			userID, name, token, err := apiLogin(base, email, password)
			fyne.Do(func() {
				spinner.Hide()
				loginBtn.Enable()
				if err != nil {
					errorLbl.SetText(err.Error())
					errorLbl.Show()
					return
				}
				a.JWT = token
				a.UserID = userID
				a.UserName = name
				a.ShowMenu()
			})
		}()
	})
	loginBtn.Importance = widget.HighImportance

	forgotBtn := widget.NewButton("Forgot password?", func() {
		a.ShowForgotPassword()
	})

	registerBtn := widget.NewButton("Create account", func() {
		a.ShowRegister()
	})

	content := container.NewCenter(container.NewVBox(
		title,
		widget.NewSeparator(),
		emailEntry,
		passwordEntry,
		errorLbl,
		spinner,
		loginBtn,
		forgotBtn,
		widget.NewSeparator(),
		registerBtn,
	))

	a.setContent(content)
}
