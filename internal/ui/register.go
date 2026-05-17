package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

// ShowRegister renders the registration screen.
func (a *App) ShowRegister() {
	title := widget.NewLabelWithStyle("Create Account", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})

	nameEntry := widget.NewEntry()
	nameEntry.SetPlaceHolder("Display name")

	emailEntry := widget.NewEntry()
	emailEntry.SetPlaceHolder("Email")

	passwordEntry := widget.NewPasswordEntry()
	passwordEntry.SetPlaceHolder("Password (min 8 chars)")

	errorLbl := widget.NewLabel("")
	errorLbl.Hide()

	registerBtn := widget.NewButton("Create Account", func() {
		name := nameEntry.Text
		email := emailEntry.Text
		password := passwordEntry.Text
		errorLbl.Hide()
		go func() {
			base := apiBaseURL(a.ServerURL)
			userID, token, err := apiRegister(base, email, password, name)
			fyne.Do(func() {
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

	backBtn := widget.NewButton("< Back to Login", func() {
		a.ShowLogin()
	})

	content := container.NewCenter(container.NewVBox(
		title,
		widget.NewSeparator(),
		nameEntry,
		emailEntry,
		passwordEntry,
		errorLbl,
		registerBtn,
		widget.NewSeparator(),
		backBtn,
	))

	a.setContent(content)
}
