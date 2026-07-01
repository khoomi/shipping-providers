package fez

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"
)

// Client is an HTTP client for the FEZ Delivery API.
type Client struct {
	userID    string
	password  string
	secretKey *string
	baseURL   string

	httpClient *http.Client
	log        *slog.Logger

	mu       sync.Mutex
	token    string
	tokenExp time.Time
}

func newClient(userID, password, baseURL string, httpClient *http.Client, log *slog.Logger) *Client {
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}

	return &Client{
		userID:     userID,
		password:   password,
		secretKey:  nil,
		baseURL:    baseURL,
		httpClient: httpClient,
		log:        log,
	}
}

// authenticate obtains a fresh bearer token from the FEZ auth endpoint.
func (c *Client) authenticate(ctx context.Context) error {
	body, err := json.Marshal(AuthRequest{
		UserID:   c.userID,
		Password: c.password,
	})
	if err != nil {
		return fmt.Errorf("fez: marshal auth request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/user/authenticate", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("fez: build auth request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("fez: auth request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("fez: read auth response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("fez: auth returned status %d: %s", resp.StatusCode, string(respBody))
	}

	var authResp AuthResponse
	if err := json.Unmarshal(respBody, &authResp); err != nil {
		return fmt.Errorf("fez: decode auth response: %w", err)
	}

	c.token = authResp.AuthDetails.AuthToken
	if c.secretKey == nil {
		c.secretKey = &authResp.OrgDetails.SecretKey
	}

	if c.log != nil {
		c.log.Info("fez: authenticated",
			"token_len", len(c.token),
			"secret_key_len", len(*c.secretKey),
			"expires", authResp.AuthDetails.ExpireToken,
		)
	}

	// Parse expiry; fall back to 50 minutes if parsing fails.
	if exp, err := time.Parse("2006-01-02 15:04:05", authResp.AuthDetails.ExpireToken); err == nil {
		c.tokenExp = exp.Add(-1 * time.Minute) // refresh 1 minute early
	} else {
		c.tokenExp = time.Now().Add(50 * time.Minute)
	}

	return nil
}

// ensureToken guarantees a valid cached token. Must be called with c.mu held.
func (c *Client) ensureToken(ctx context.Context) error {
	if c.token != "" && time.Now().Before(c.tokenExp) {
		return nil
	}
	return c.authenticate(ctx)
}

// doRequest executes an HTTP request with auth headers.
// On a 401 response it re-authenticates once and retries.
func (c *Client) doRequest(ctx context.Context, method, path string, body []byte) ([]byte, error) {
	c.mu.Lock()
	if err := c.ensureToken(ctx); err != nil {
		c.mu.Unlock()
		return nil, err
	}
	token := c.token
	c.mu.Unlock()

	respBody, statusCode, err := c.executeRequest(ctx, method, path, body, token)
	if err != nil {
		return nil, err
	}

	// On 401, refresh token and retry once.
	if statusCode == http.StatusUnauthorized {
		c.mu.Lock()
		if err := c.authenticate(ctx); err != nil {
			c.mu.Unlock()
			return nil, fmt.Errorf("fez: re-auth after 401: %w", err)
		}
		token = c.token
		c.mu.Unlock()

		respBody, statusCode, err = c.executeRequest(ctx, method, path, body, token)
		if err != nil {
			return nil, err
		}
	}

	if statusCode < 200 || statusCode >= 300 {
		return nil, fmt.Errorf("fez: %s %s returned status %d: %s", method, path, statusCode, string(respBody))
	}

	return respBody, nil
}

func (c *Client) executeRequest(ctx context.Context, method, path string, body []byte, token string) ([]byte, int, error) {
	var bodyReader io.Reader
	if body != nil {
		bodyReader = bytes.NewReader(body)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
	if err != nil {
		return nil, 0, fmt.Errorf("fez: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	if c.secretKey != nil {
		req.Header.Set("secret-key", *c.secretKey)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("fez: request %s %s: %w", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, 0, fmt.Errorf("fez: read response: %w", err)
	}

	return respBody, resp.StatusCode, nil
}

// Post sends a POST request to the given path with a JSON body.
func (c *Client) Post(ctx context.Context, path string, body []byte) ([]byte, error) {
	return c.doRequest(ctx, http.MethodPost, path, body)
}

// Get sends a GET request to the given path.
func (c *Client) Get(ctx context.Context, path string) ([]byte, error) {
	return c.doRequest(ctx, http.MethodGet, path, nil)
}

// Delete sends a DELETE request to the given path with a JSON body.
func (c *Client) Delete(ctx context.Context, path string, body []byte) ([]byte, error) {
	return c.doRequest(ctx, http.MethodDelete, path, body)
}