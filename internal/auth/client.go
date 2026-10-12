package auth

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// Client calls the Neon Auth (Better Auth) HTTP API.
// Configure NEON_AUTH_URL from Neon Console → Auth → Auth URL.
type Client struct {
	baseURL string
	origin  string // derived from baseURL; required by Better Auth CSRF check
	http    *http.Client
}

func New(baseURL string) *Client {
	// derive origin (scheme + host) from the auth URL
	origin := baseURL
	if u, err := url.Parse(baseURL); err == nil {
		origin = u.Scheme + "://" + u.Host
	}
	return &Client{
		baseURL: baseURL,
		origin:  origin,
		http:    &http.Client{Timeout: 10 * time.Second},
	}
}

type authResponse struct {
	Token string `json:"token"`
	User  struct {
		ID    string `json:"id"`
		Email string `json:"email"`
		Name  string `json:"name"`
	} `json:"user"`
}

// Register calls POST {baseURL}/sign-up/email.
func (c *Client) Register(email, password, name string) (userID, token string, err error) {
	body, _ := json.Marshal(map[string]string{
		"email":    email,
		"password": password,
		"name":     name,
	})
	req, _ := http.NewRequest(http.MethodPost, c.baseURL+"/sign-up/email", bytes.NewReader(body))
	c.setHeaders(req)
	var resp authResponse
	if err := c.do(req, &resp); err != nil {
		return "", "", err
	}
	if resp.Token == "" || resp.User.ID == "" {
		return "", "", fmt.Errorf("auth: empty token or user ID in register response")
	}
	return resp.User.ID, resp.Token, nil
}

// Login calls POST {baseURL}/sign-in/email.
func (c *Client) Login(email, password string) (userID, name, token string, err error) {
	body, _ := json.Marshal(map[string]string{
		"email":    email,
		"password": password,
	})
	req, _ := http.NewRequest(http.MethodPost, c.baseURL+"/sign-in/email", bytes.NewReader(body))
	c.setHeaders(req)
	var resp authResponse
	if err := c.do(req, &resp); err != nil {
		return "", "", "", err
	}
	if resp.Token == "" || resp.User.ID == "" {
		return "", "", "", fmt.Errorf("auth: empty token or user ID in login response")
	}
	return resp.User.ID, resp.User.Name, resp.Token, nil
}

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
	endpoint := c.baseURL + "/reset-password?token=" + url.QueryEscape(token)
	req, _ := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	c.setHeaders(req)
	var out struct{}
	return c.do(req, &out)
}

func (c *Client) setHeaders(req *http.Request) {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", c.origin)
}

func (c *Client) do(req *http.Request, out any) error {
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		var errBody struct {
			Message string `json:"message"`
		}
		json.NewDecoder(resp.Body).Decode(&errBody)
		if errBody.Message != "" {
			return fmt.Errorf("auth: %s", errBody.Message)
		}
		return fmt.Errorf("auth API error %s", resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
