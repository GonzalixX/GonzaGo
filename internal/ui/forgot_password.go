package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
)

// ShowForgotPassword renders the "forgot password" screen.
// On success it replaces the screen with a static confirmation message.
func (a *App) ShowForgotPassword() {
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
				backBtn := widget.NewButton("Back to Login", func() { a.ShowLogin() })
				confirmed := container.NewVBox(
					widthEnforcer(380),
					widget.NewLabelWithStyle("Email sent", fyne.TextAlignCenter, fyne.TextStyle{Bold: true}),
					vSpacer(8),
					msg,
					vSpacer(20),
					widget.NewSeparator(),
					vSpacer(20),
					backBtn,
				)
				a.setContent(container.NewVBox(
					layout.NewSpacer(),
					container.NewCenter(bigTitle("GonzaGo")),
					vSpacer(50),
					container.NewCenter(confirmed),
					layout.NewSpacer(),
				))
			})
		}()
	})
	sendBtn.Importance = widget.HighImportance

	backBtn := widget.NewButton("Back to Login", func() {
		a.ShowLogin()
	})

	form := container.NewVBox(
		widthEnforcer(380),
		emailEntry,
		vSpacer(4),
		errorLbl,
		spinner,
		vSpacer(14),
		sendBtn,
		vSpacer(20),
		widget.NewSeparator(),
		vSpacer(20),
		backBtn,
	)

	content := container.NewVBox(
		layout.NewSpacer(),
		container.NewCenter(bigTitle("GonzaGo")),
		vSpacer(10),
		container.NewCenter(screenSubtitle("Reset your password")),
		vSpacer(50),
		container.NewCenter(form),
		layout.NewSpacer(),
	)

	a.setContent(content)
}
