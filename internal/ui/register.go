package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
)

// ShowRegister renders the registration screen.
func (a *App) ShowRegister() {
	nameEntry := widget.NewEntry()
	nameEntry.SetPlaceHolder("Display name")

	emailEntry := widget.NewEntry()
	emailEntry.SetPlaceHolder("Email")

	passwordEntry := widget.NewPasswordEntry()
	passwordEntry.SetPlaceHolder("Password (min 8 chars)")

	errorLbl := widget.NewLabel("")
	errorLbl.Hide()

	spinner := widget.NewProgressBarInfinite()
	spinner.Hide()

	var registerBtn *widget.Button
	registerBtn = widget.NewButton("Create Account", func() {
		name := nameEntry.Text
		email := emailEntry.Text
		password := passwordEntry.Text
		errorLbl.Hide()
		registerBtn.Disable()
		spinner.Show()
		go func() {
			base := apiBaseURL(a.ServerURL)
			userID, token, err := apiRegister(base, email, password, name)
			fyne.Do(func() {
				spinner.Hide()
				registerBtn.Enable()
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
	registerBtn.Importance = widget.HighImportance

	backBtn := widget.NewButton("Back to Login", func() {
		a.ShowLogin()
	})

	form := container.NewVBox(
		widthEnforcer(380),
		nameEntry,
		vSpacer(6),
		emailEntry,
		vSpacer(6),
		passwordEntry,
		vSpacer(4),
		errorLbl,
		spinner,
		vSpacer(14),
		registerBtn,
		vSpacer(20),
		widget.NewSeparator(),
		vSpacer(20),
		backBtn,
	)

	content := container.NewVBox(
		layout.NewSpacer(),
		container.NewCenter(bigTitle("GonzaGo")),
		vSpacer(10),
		container.NewCenter(screenSubtitle("Create your account")),
		vSpacer(50),
		container.NewCenter(form),
		layout.NewSpacer(),
	)

	a.setContent(content)
}
