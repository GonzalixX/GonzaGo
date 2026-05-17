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
