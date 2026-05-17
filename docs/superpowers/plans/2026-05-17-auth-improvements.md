# Auth Improvements Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add detailed error messages, loading spinners, a logout button, and a full password-reset flow to GonzaGo's auth UI.

**Architecture:** All changes are in `internal/ui/`, `internal/auth/`, and `cmd/server/main.go`. The WASM entry point (`cmd/client/main_js.go`) detects a `/reset-password?token=xxx` URL at startup and passes the token to `ui.NewApp`. The server adds two new endpoints that proxy to Neon Auth's forget/reset-password APIs.

**Tech Stack:** Go 1.22+, Fyne v2 (UI), Neon Auth / Better Auth REST API, `net/http` (server), `syscall/js` (WASM).

---

## File Map

| File | Action | Responsibility |
|------|--------|----------------|
| `internal/ui/api.go` | Modify | Read error body; add `apiForgotPassword`, `apiResetPassword` |
| `internal/ui/login.go` | Modify | Spinner, disable/enable button, "Forgot password?" link |
| `internal/ui/register.go` | Modify | Spinner, disable/enable button |
| `internal/ui/lobby.go` | Modify | Logout button in `ShowMenu()` |
| `internal/ui/app.go` | Modify | `NewApp` accepts `resetToken string` as 3rd param |
| `internal/ui/forgot_password.go` | Create | `ShowForgotPassword()` screen |
| `internal/ui/reset_password.go` | Create | `ShowResetPassword(token)` screen |
| `internal/auth/client.go` | Modify | `ForgotPassword`, `ResetPassword` methods |
| `cmd/server/main.go` | Modify | `/api/auth/forgot-password` and `/api/auth/reset-password` handlers |
| `cmd/client/main.go` | Modify | Pass `""` as `resetToken` to `NewApp` |
| `cmd/client/main_js.go` | Modify | Detect `/reset-password?token=xxx`; pass token to `NewApp` |

---

## Task 1: Fix error messages in `api.go`

**Files:**
- Modify: `internal/ui/api.go`

The server returns the real error text (e.g., `"auth: Invalid email or password"`) as plain text in the HTTP response body. Currently `apiLogin`/`apiRegister` ignore the body on error and return a generic status string. Fix this by reading and using the body, stripping the `"auth: "` prefix that the auth client adds.

- [ ] **Step 1: Replace `apiLogin` and `apiRegister` in `internal/ui/api.go`**

Replace the entire file with:

```go
package ui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

var apiHTTP = &http.Client{Timeout: 10 * time.Second}

// apiBaseURL converts a WebSocket URL to its HTTP equivalent.
// "wss://host/ws" → "https://host", "ws://host/ws" → "http://host"
func apiBaseURL(serverURL string) string {
	u := serverURL
	switch {
	case strings.HasPrefix(u, "wss://"):
		u = "https://" + u[6:]
	case strings.HasPrefix(u, "ws://"):
		u = "http://" + u[5:]
	}
	return strings.TrimSuffix(u, "/ws")
}

type apiAuthResponse struct {
	UserID string `json:"user_id"`
	Name   string `json:"name"`
	Token  string `json:"token"`
}

// readErrBody reads the response body as a plain-text error message.
// Strips the "auth: " prefix the server adds. Falls back to the HTTP status.
func readErrBody(resp *http.Response) error {
	raw, _ := io.ReadAll(resp.Body)
	text := strings.TrimSpace(string(raw))
	text = strings.TrimPrefix(text, "auth: ")
	if text == "" {
		text = resp.Status
	}
	return fmt.Errorf("%s", text)
}

func apiLogin(baseURL, email, password string) (userID, name, token string, err error) {
	body, _ := json.Marshal(map[string]string{"email": email, "password": password})
	resp, err := apiHTTP.Post(baseURL+"/api/auth/login", "application/json", bytes.NewReader(body))
	if err != nil {
		return "", "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", "", readErrBody(resp)
	}
	var r apiAuthResponse
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil || r.Token == "" {
		return "", "", "", fmt.Errorf("invalid response from server")
	}
	return r.UserID, r.Name, r.Token, nil
}

func apiRegister(baseURL, email, password, name string) (userID, token string, err error) {
	body, _ := json.Marshal(map[string]string{"email": email, "password": password, "name": name})
	resp, err := apiHTTP.Post(baseURL+"/api/auth/register", "application/json", bytes.NewReader(body))
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		return "", "", readErrBody(resp)
	}
	var r apiAuthResponse
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil || r.Token == "" {
		return "", "", fmt.Errorf("invalid response from server")
	}
	return r.UserID, r.Token, nil
}

func apiForgotPassword(baseURL, email string) error {
	body, _ := json.Marshal(map[string]string{"email": email})
	resp, err := apiHTTP.Post(baseURL+"/api/auth/forgot-password", "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return readErrBody(resp)
	}
	return nil
}

func apiResetPassword(baseURL, token, newPassword string) error {
	body, _ := json.Marshal(map[string]string{"token": token, "new_password": newPassword})
	resp, err := apiHTTP.Post(baseURL+"/api/auth/reset-password", "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return readErrBody(resp)
	}
	return nil
}
```

- [ ] **Step 2: Verify it compiles**

```powershell
go build ./internal/ui/...
```

Expected: no output (success).

- [ ] **Step 3: Commit**

```powershell
git add internal/ui/api.go
git commit -m "fix(auth): read error body for detailed login/register error messages"
```

---

## Task 2: Add loading spinner to login screen

**Files:**
- Modify: `internal/ui/login.go`

- [ ] **Step 1: Replace `internal/ui/login.go`**

```go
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
```

- [ ] **Step 2: Verify it compiles**

```powershell
go build ./internal/ui/...
```

Expected: fails with `a.ShowForgotPassword undefined` — that screen is added in Task 6. This is expected at this stage; the plan wires everything up before the final build check.

- [ ] **Step 3: Commit (will be squashed-safe — build fixed in Task 6)**

```powershell
git add internal/ui/login.go
git commit -m "feat(ui): add loading spinner and forgot-password link to login screen"
```

---

## Task 3: Add loading spinner to register screen

**Files:**
- Modify: `internal/ui/register.go`

- [ ] **Step 1: Replace `internal/ui/register.go`**

```go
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
		spinner,
		registerBtn,
		widget.NewSeparator(),
		backBtn,
	))

	a.setContent(content)
}
```

- [ ] **Step 2: Commit**

```powershell
git add internal/ui/register.go
git commit -m "feat(ui): add loading spinner to register screen"
```

---

## Task 4: Add logout button to main menu

**Files:**
- Modify: `internal/ui/lobby.go` — `ShowMenu()` function only

- [ ] **Step 1: Add logout button to `ShowMenu()` in `internal/ui/lobby.go`**

Find the section in `ShowMenu()` that builds the content VBox (around line 98) and add a logout button. The full `ShowMenu` function becomes:

```go
// ShowMenu renders the main menu screen.
func (a *App) ShowMenu() {
	title := widget.NewLabelWithStyle("GonzaGo", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	subtitle := widget.NewLabelWithStyle("Go game for two players", fyne.TextAlignCenter, fyne.TextStyle{Italic: true})

	sizeSelect := widget.NewSelect([]string{"9×9", "13×13", "19×19"}, nil)
	sizeSelect.SetSelected("9×9")

	komiEntry := widget.NewEntry()
	komiEntry.SetText("6.5")
	komiEntry.SetPlaceHolder("komi (e.g. 6.5)")

	boardSize := func() int {
		switch sizeSelect.Selected {
		case "13×13":
			return 13
		case "19×19":
			return 19
		default:
			return 9
		}
	}

	localBtn := widget.NewButton("Play Local (2 players, same device)", func() {
		a.startLocalGame(boardSize(), parseKomi(komiEntry.Text))
	})
	localBtn.Importance = widget.HighImportance

	onlineBtn := widget.NewButton("Play Online", func() {
		size := boardSize()
		komi := parseKomi(komiEntry.Text)
		name := a.UserName
		go func() {
			wsURL := a.ServerURL
			if a.JWT != "" {
				wsURL += "?token=" + a.JWT
			}
			sc, err := signaling.Connect(wsURL)
			if err != nil {
				fyne.Do(func() {
					dialog.ShowError(err, a.win)
				})
				return
			}
			sc.Send(signaling.Message{Type: "register", Name: name})
			// Wait for welcome
			for msg := range sc.Recv() {
				if msg.Type == "welcome" {
					myID := msg.PlayerID
					fyne.Do(func() {
						a.ShowLobby(sc, myID, name, size, komi, msg.Players)
					})
					return
				}
				if msg.Type == "error" {
					sc.Close()
					fyne.Do(func() {
						dialog.ShowError(fmt.Errorf("server error: %s", msg.ErrorText), a.win)
					})
					return
				}
			}
		}()
	})

	logoutBtn := widget.NewButton("Logout", func() {
		a.JWT = ""
		a.UserID = ""
		a.UserName = ""
		a.ShowLogin()
	})

	userLbl := widget.NewLabelWithStyle(fmt.Sprintf("Logged in as: %s", a.UserName), fyne.TextAlignCenter, fyne.TextStyle{Italic: true})
	serverLbl := widget.NewLabelWithStyle(fmt.Sprintf("Server: %s", a.ServerURL), fyne.TextAlignCenter, fyne.TextStyle{Italic: true})

	configRow := container.NewHBox(
		widget.NewLabel("Board:"), sizeSelect,
		widget.NewLabel("Komi:"), komiEntry,
	)

	content := container.NewCenter(container.NewVBox(
		title,
		subtitle,
		widget.NewSeparator(),
		configRow,
		localBtn,
		onlineBtn,
		widget.NewSeparator(),
		userLbl,
		serverLbl,
		logoutBtn,
	))

	a.setContent(content)
}
```

- [ ] **Step 2: Verify compile**

```powershell
go build ./internal/ui/...
```

Expected: same `ShowForgotPassword undefined` error as Task 2 — still expected.

- [ ] **Step 3: Commit**

```powershell
git add internal/ui/lobby.go
git commit -m "feat(ui): add logout button to main menu"
```

---

## Task 5: Add `ForgotPassword` and `ResetPassword` to auth client

**Files:**
- Modify: `internal/auth/client.go`

Better Auth API:
- `POST {baseURL}/forget-password` body: `{email, redirectTo}` — sends reset email
- `POST {baseURL}/reset-password?token={token}` body: `{newPassword}` — completes reset

- [ ] **Step 1: Add the two methods to `internal/auth/client.go`**

Append after the existing `Login` method (before `setHeaders`):

```go
// ForgotPassword calls POST {baseURL}/forget-password.
// redirectTo is the URL the reset link will point to (e.g. "https://gonzago.onrender.com/reset-password").
func (c *Client) ForgotPassword(email, redirectTo string) error {
	body, _ := json.Marshal(map[string]string{
		"email":      email,
		"redirectTo": redirectTo,
	})
	req, _ := http.NewRequest(http.MethodPost, c.baseURL+"/forget-password", bytes.NewReader(body))
	c.setHeaders(req)
	var out struct{}
	return c.do(req, &out)
}

// ResetPassword calls POST {baseURL}/reset-password?token={token}.
func (c *Client) ResetPassword(token, newPassword string) error {
	body, _ := json.Marshal(map[string]string{"newPassword": newPassword})
	url := c.baseURL + "/reset-password?token=" + token
	req, _ := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	c.setHeaders(req)
	var out struct{}
	return c.do(req, &out)
}
```

- [ ] **Step 2: Verify compile**

```powershell
go build ./internal/auth/...
```

Expected: no output (success).

- [ ] **Step 3: Commit**

```powershell
git add internal/auth/client.go
git commit -m "feat(auth): add ForgotPassword and ResetPassword client methods"
```

---

## Task 6: Add forgot/reset password server endpoints

**Files:**
- Modify: `cmd/server/main.go`

- [ ] **Step 1: Add `PUBLIC_URL` env var and register new routes in `main()`**

In `main()`, after the existing `authClient` block, add:

```go
publicURL := envOrDefault("PUBLIC_URL", "https://gonzago.onrender.com")
```

Then extend the existing `if authClient != nil && database != nil` block to also register the new endpoints:

```go
if authClient != nil && database != nil {
    mux.HandleFunc("/api/auth/register", makeRegisterHandler(authClient, database))
    mux.HandleFunc("/api/auth/login", makeLoginHandler(authClient, database))
    mux.HandleFunc("/api/auth/forgot-password", makeForgotPasswordHandler(authClient, publicURL))
    mux.HandleFunc("/api/auth/reset-password", makeResetPasswordHandler(authClient))
}
```

- [ ] **Step 2: Add the two handler constructors at the bottom of `cmd/server/main.go`**

```go
func makeForgotPasswordHandler(a *auth.Client, publicURL string) http.HandlerFunc {
	redirectTo := publicURL + "/reset-password"
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Email string `json:"email"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Email == "" {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		if err := a.ForgotPassword(req.Email, redirectTo); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"message": "email sent"})
	}
}

func makeResetPasswordHandler(a *auth.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Token       string `json:"token"`
			NewPassword string `json:"new_password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Token == "" || req.NewPassword == "" {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		if err := a.ResetPassword(req.Token, req.NewPassword); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"message": "password reset"})
	}
}
```

- [ ] **Step 3: Verify compile**

```powershell
go build ./cmd/server/...
```

Expected: no output (success).

- [ ] **Step 4: Commit**

```powershell
git add cmd/server/main.go
git commit -m "feat(server): add forgot-password and reset-password API endpoints"
```

---

## Task 7: Update `NewApp` signature and callers

**Files:**
- Modify: `internal/ui/app.go`
- Modify: `cmd/client/main.go`
- Modify: `cmd/client/main_js.go`

- [ ] **Step 1: Update `internal/ui/app.go`**

Replace the file:

```go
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
```

- [ ] **Step 2: Update desktop entry point `cmd/client/main.go`**

Replace the `ui.NewApp` call:

```go
ui.NewApp(a, serverURL, "").Run()
```

Full file for reference:

```go
//go:build !js

// client: GonzaGo fyne desktop application.
// Usage: go run ./cmd/client [server-url]
// Configuration: SERVER_URL env var, or .env file in project root (see .env.example)
package main

import (
	"os"

	"fyne.io/fyne/v2/app"
	"github.com/gonzabobillo/gonzago/internal/ui"
	"github.com/joho/godotenv"
)

func init() {
	_ = godotenv.Load()
}

func main() {
	serverURL := os.Getenv("SERVER_URL")
	if serverURL == "" && len(os.Args) > 1 {
		serverURL = os.Args[1]
	}
	if serverURL == "" {
		serverURL = "wss://gonzago.onrender.com/ws"
	}

	a := app.NewWithID("com.gonzabobillo.gonzago")
	a.SetIcon(resourceIconPng)
	ui.NewApp(a, serverURL, "").Run()
}
```

- [ ] **Step 3: Update WASM entry point `cmd/client/main_js.go`**

Replace the file:

```go
//go:build js

// client (WASM): GonzaGo running in the browser.
package main

import (
	"net/url"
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

	var resetToken string
	if loc.Get("pathname").String() == "/reset-password" {
		search := loc.Get("search").String()
		if len(search) > 1 {
			q, _ := url.ParseQuery(search[1:]) // strip leading "?"
			resetToken = q.Get("token")
		}
	}

	a := app.NewWithID("com.gonzabobillo.gonzago")
	a.SetIcon(resourceIconPng)
	ui.NewApp(a, serverURL, resetToken).Run()
}
```

- [ ] **Step 4: Verify compile (non-WASM)**

```powershell
go build ./internal/ui/...
```

Expected: `ShowForgotPassword` and `ShowResetPassword` still undefined — fixed in Tasks 8 and 9.

- [ ] **Step 5: Commit**

```powershell
git add internal/ui/app.go cmd/client/main.go cmd/client/main_js.go
git commit -m "feat(ui): update NewApp to accept resetToken for password-reset WASM flow"
```

---

## Task 8: Create `ShowForgotPassword` screen

**Files:**
- Create: `internal/ui/forgot_password.go`

- [ ] **Step 1: Create `internal/ui/forgot_password.go`**

```go
package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

// ShowForgotPassword renders the "forgot password" screen.
// On success it shows a static confirmation message.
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
				// Replace screen with confirmation message.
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
```

- [ ] **Step 2: Verify compile**

```powershell
go build ./internal/ui/...
```

Expected: only `ShowResetPassword undefined` now — fixed in Task 9.

- [ ] **Step 3: Commit**

```powershell
git add internal/ui/forgot_password.go
git commit -m "feat(ui): add forgot-password screen"
```

---

## Task 9: Create `ShowResetPassword` screen

**Files:**
- Create: `internal/ui/reset_password.go`

- [ ] **Step 1: Create `internal/ui/reset_password.go`**

```go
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
				// Replace screen with success + navigate to login.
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
```

- [ ] **Step 2: Verify full build compiles cleanly**

```powershell
go build ./internal/ui/...
go build ./cmd/server/...
```

Expected: no output on both (success).

- [ ] **Step 3: Run existing tests**

```powershell
go test ./internal/...
```

Expected: all pass (no regressions).

- [ ] **Step 4: Commit**

```powershell
git add internal/ui/reset_password.go
git commit -m "feat(ui): add reset-password screen (WASM flow)"
```

---

## Task 10: Build WASM and do end-to-end smoke test

**Files:** no code changes — build + manual test.

- [ ] **Step 1: Build WASM client**

```powershell
$env:GOOS="js"; $env:GOARCH="wasm"
go build -o web/gonzago.wasm ./cmd/client
$env:GOOS=""; $env:GOARCH=""
```

Expected: exits cleanly, `web/gonzago.wasm` updated.

- [ ] **Step 2: Start local server**

```powershell
go run ./cmd/server
```

- [ ] **Step 3: Manual smoke test — login errors**

Open http://localhost:8080 in a browser.
1. Try to log in with wrong credentials → error label should show the real message (e.g., "Invalid email or password"), not "login failed (401)".
2. Check that spinner appears and button is disabled while the request is in flight.

- [ ] **Step 4: Manual smoke test — register errors**

Click "Create account".
1. Try to register with a taken email → error label shows the real message.
2. Spinner visible during request.

- [ ] **Step 5: Manual smoke test — logout**

Log in successfully → main menu → click "Logout" → should return to login screen with cleared state.

- [ ] **Step 6: Manual smoke test — forgot password**

Click "Forgot password?" → enter a valid email → click "Send reset email" → confirmation message should appear.

- [ ] **Step 7: Commit any fixups found during smoke test**

If no changes: skip. If fixes needed: make them, then `git add ... && git commit -m "fix(auth): ..."`
