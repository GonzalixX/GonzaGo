package ui

import (
	"bytes"
	"encoding/json"
	"fmt"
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

func apiLogin(baseURL, email, password string) (userID, name, token string, err error) {
	body, _ := json.Marshal(map[string]string{"email": email, "password": password})
	resp, err := apiHTTP.Post(baseURL+"/api/auth/login", "application/json", bytes.NewReader(body))
	if err != nil {
		return "", "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", "", fmt.Errorf("login failed (%s)", resp.Status)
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
		return "", "", fmt.Errorf("register failed (%s)", resp.Status)
	}
	var r apiAuthResponse
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil || r.Token == "" {
		return "", "", fmt.Errorf("invalid response from server")
	}
	return r.UserID, r.Token, nil
}
