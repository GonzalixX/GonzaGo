package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
)

// ShowLogin renders the login screen.
func (a *App) ShowLogin() {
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

	form := container.NewVBox(
		widthEnforcer(380),
		emailEntry,
		vSpacer(6),
		passwordEntry,
		vSpacer(4),
		errorLbl,
		spinner,
		vSpacer(14),
		loginBtn,
		vSpacer(8),
		forgotBtn,
		vSpacer(20),
		widget.NewSeparator(),
		vSpacer(20),
		registerBtn,
	)

	content := container.NewVBox(
		layout.NewSpacer(),
		container.NewCenter(bigTitle("GonzaGo")),
		vSpacer(10),
		container.NewCenter(screenSubtitle("The Ancient Game of Go")),
		vSpacer(50),
		container.NewCenter(form),
		layout.NewSpacer(),
	)

	a.setContent(content)
}
