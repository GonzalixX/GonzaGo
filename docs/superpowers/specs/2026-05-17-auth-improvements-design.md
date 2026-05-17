# Auth Improvements — Design Spec
_Date: 2026-05-17_

## Overview

Four improvements to GonzaGo's authentication UX:
1. Detailed error messages on login/register failures
2. Loading spinner during async auth requests
3. Logout button in the main menu
4. Full password-reset flow (forgot password + set new password)

---

## 1. Detailed Error Messages

**Problem:** `internal/ui/api.go` currently returns generic errors like `"login failed (401 Unauthorized)"` without reading the HTTP response body. The server sends the real error text (e.g., `"auth: Invalid email or password"`) as plain text in the body via `http.Error`.

**Fix:** In `apiLogin` and `apiRegister`, when `resp.StatusCode` is not the expected code, read the body, trim whitespace, and use it as the error message. Fall back to the HTTP status string if the body is empty.

No server-side changes needed.

---

## 2. Loading Spinner

**Problem:** Between button click and HTTP response, the UI gives no feedback. Users may click multiple times.

**Fix:** In `ShowLogin()` and `ShowRegister()`:
- Add a `widget.NewProgressBarInfinite()`, hidden by default.
- On button click: hide the error label, disable the button, show the spinner.
- On response (success or error): stop and hide the spinner, re-enable the button.
- On error: also show the error label with the message.

Fyne's `widget.Button.Disable()` / `.Enable()` and `widget.ProgressBarInfinite.Show()` / `.Hide()` handle this cleanly.

---

## 3. Logout Button

**Problem:** No way to switch accounts without restarting the app.

**Fix:** Add a "Logout" button to `ShowMenu()` in `internal/ui/lobby.go`.

On click:
1. Clear `a.JWT`, `a.UserID`, `a.UserName` (set to `""`).
2. Call `a.ShowLogin()`.

No server call — the Neon Auth session expires on its own. This is sufficient for the use case.

---

## 4. Password Reset Flow

### Overview

Uses Neon Auth (Better Auth) email-based reset. Two new server endpoints and three new UI screens.

### Better Auth API calls

| Step | Method | Path | Body |
|------|--------|------|------|
| Initiate reset | POST | `{NEON_AUTH_URL}/forget-password` | `{email, redirectTo}` |
| Complete reset | POST | `{NEON_AUTH_URL}/reset-password` | `{newPassword, token}` |

`redirectTo` is set to `{serverBaseURL}/reset-password` so the email link becomes `https://gonzago.onrender.com/reset-password?token=xxx`.

### Server endpoints

**`POST /api/auth/forgot-password`**
- Body: `{email: string}`
- Calls `auth.Client.ForgotPassword(email, redirectTo)`
- Returns 200 `{"message": "email sent"}` or 400 on error.
- `redirectTo` is derived from the `Origin` header or a configured `PUBLIC_URL` env var (fallback: `https://gonzago.onrender.com`).

**`POST /api/auth/reset-password`**
- Body: `{token: string, new_password: string}`
- Calls `auth.Client.ResetPassword(token, newPassword)`
- Returns 200 `{"message": "password reset"}` or 400 on error.

Both endpoints only registered when `authClient != nil && database != nil`.

### Auth client methods (new)

```go
func (c *Client) ForgotPassword(email, redirectTo string) error
func (c *Client) ResetPassword(token, newPassword string) error
```

Both follow the same pattern as `Login`/`Register`: marshal JSON, set headers, call `c.do`.

### UI — new screens

**`ShowForgotPassword()`** (new file `internal/ui/forgot_password.go`)
- Email entry + "Send reset email" button + back link to login.
- Spinner while request is in flight.
- On success: replace the screen with a static message "Check your email — click the link to reset your password."
- Works identically in WASM and desktop. On desktop, the user follows the link in their browser (which loads the WASM app at `/reset-password?token=...`).

**`ShowResetPassword(token string)`** (new file `internal/ui/reset_password.go`)
- New-password entry + "Set new password" button.
- Spinner while request is in flight.
- On success: show "Password updated — please log in." then call `ShowLogin()`.
- Called only from WASM startup when the URL path is `/reset-password`.

### WASM entry point change (`cmd/client/main_js.go`)

At startup, read `window.location.pathname` and `window.location.search`:
- If pathname is `/reset-password`: extract `token` query param, call `ui.NewApp(..., token)`.
- Otherwise: call `ui.NewApp(..., "")`.

### `ui.NewApp` signature change

```go
func NewApp(a fyne.App, serverURL, resetToken string) *App
```

In `NewApp`:
- If `resetToken != ""`: call `app.ShowResetPassword(resetToken)`.
- Else: call `app.ShowLogin()` (current behavior).

Desktop `main.go` passes `""` for `resetToken`.

### Login screen change

Add a small "Forgot password?" button/link below the login form that calls `a.ShowForgotPassword()`.

---

## File changeset

| File | Change |
|------|--------|
| `internal/ui/api.go` | Read error body; add `apiForgotPassword`, `apiResetPassword` |
| `internal/ui/login.go` | Add spinner, disable button, "Forgot password?" link |
| `internal/ui/register.go` | Add spinner, disable button |
| `internal/ui/lobby.go` | Add Logout button to `ShowMenu()` |
| `internal/ui/app.go` | Change `NewApp` signature to include `resetToken` |
| `internal/ui/forgot_password.go` | New screen |
| `internal/ui/reset_password.go` | New screen |
| `internal/auth/client.go` | Add `ForgotPassword`, `ResetPassword` methods |
| `cmd/server/main.go` | Add `/api/auth/forgot-password`, `/api/auth/reset-password` handlers |
| `cmd/client/main_js.go` | Detect `/reset-password?token=xxx` URL, pass token to `NewApp` |
| `cmd/client/main.go` | Update `NewApp` call to pass `""` as reset token |

---

## Constraints

- No circular imports — auth package does not import ui; ui calls server API via HTTP.
- WASM-compatible: no `os.Open`, no CGO, no platform-specific calls in WASM path.
- `ShowMenu()` is in `lobby.go` (no separate `menu.go` exists).
- Error text from Neon Auth is prefixed with `"auth: "` by `auth.Client.do()` — strip this prefix before showing to the user for a cleaner UX.
