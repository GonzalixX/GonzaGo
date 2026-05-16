package auth

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// Client calls the Stack Auth REST API (Neon Auth backend).
// Configure STACK_AUTH_API_URL, STACK_PROJECT_ID, STACK_SECRET_KEY from Neon Console → Auth.
type Client struct {
	apiURL    string
	projectID string
	secretKey string
	http      *http.Client
}

func New(apiURL, projectID, secretKey string) *Client {
	return &Client{
		apiURL:    apiURL,
		projectID: projectID,
		secretKey: secretKey,
		http:      &http.Client{Timeout: 10 * time.Second},
	}
}

type authResponse struct {
	AccessToken string `json:"access_token"`
	UserID      string `json:"user_id"`
}

type meResponse struct {
	ID           string `json:"id"`
	PrimaryEmail string `json:"primary_email"`
	DisplayName  string `json:"display_name"`
}

// Register creates a new user. Email verification must be disabled in the Stack Auth dashboard.
func (c *Client) Register(email, password, name string) (userID, token string, err error) {
	body, _ := json.Marshal(map[string]any{
		"email":                     email,
		"password":                  password,
		"display_name":              name,
		"verification_callback_url": "https://example.com", // placeholder; disable verification in dashboard
	})
	req, _ := http.NewRequest(http.MethodPost, c.apiURL+"/api/v1/auth/password/sign-up", bytes.NewReader(body))
	c.setServerHeaders(req)
	var resp authResponse
	if err := c.do(req, &resp); err != nil {
		return "", "", err
	}
	return resp.UserID, resp.AccessToken, nil
}

// Login authenticates an existing user and returns the userID and access token.
func (c *Client) Login(email, password string) (userID, token string, err error) {
	body, _ := json.Marshal(map[string]string{
		"email":    email,
		"password": password,
	})
	req, _ := http.NewRequest(http.MethodPost, c.apiURL+"/api/v1/auth/password/sign-in", bytes.NewReader(body))
	c.setServerHeaders(req)
	var resp authResponse
	if err := c.do(req, &resp); err != nil {
		return "", "", err
	}
	return resp.UserID, resp.AccessToken, nil
}

// ValidateToken calls /users/me with the bearer token to verify it and return the userID.
func (c *Client) ValidateToken(token string) (userID, email, displayName string, err error) {
	req, _ := http.NewRequest(http.MethodGet, c.apiURL+"/api/v1/users/me", nil)
	req.Header.Set("x-stack-project-id", c.projectID)
	req.Header.Set("x-stack-access-type", "client")
	req.Header.Set("Authorization", "Bearer "+token)
	var resp meResponse
	if err := c.do(req, &resp); err != nil {
		return "", "", "", err
	}
	return resp.ID, resp.PrimaryEmail, resp.DisplayName, nil
}

func (c *Client) setServerHeaders(req *http.Request) {
	req.Header.Set("x-stack-project-id", c.projectID)
	req.Header.Set("x-stack-secret-server-key", c.secretKey)
	req.Header.Set("Content-Type", "application/json")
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
