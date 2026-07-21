package fez

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	shipproviders "github.com/khoomi/shipproviders"
)

// Client wraps the shared HTTP transport with FEZ token lifecycle management.
type Client struct {
	http      *shipproviders.HTTPClient
	userID    string
	password  string
	secretKey *string
	log       *slog.Logger

	mu       sync.Mutex
	token    string
	tokenExp time.Time
}

func newClient(userID, password, baseURL string, httpClient *http.Client, log *slog.Logger) *Client {
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	return &Client{
		http: shipproviders.NewHTTPClient(shipproviders.ClientConfig{
			Name:       shipproviders.NameFEZ,
			BaseURL:    baseURL,
			HTTPClient: httpClient,
			Logger:     log,
		}),
		userID:   userID,
		password: password,
		log:      log,
	}
}

func (c *Client) authenticate(ctx context.Context) error {
	body, err := json.Marshal(AuthRequest{
		UserID:   c.userID,
		Password: c.password,
	})
	if err != nil {
		return fmt.Errorf("fez: marshal auth request: %w", err)
	}

	respBody, status, err := c.http.Execute(ctx, http.MethodPost, "/user/authenticate", body)
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return fmt.Errorf("fez: auth returned status %d: %s", status, string(respBody))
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

	if exp, err := time.Parse("2006-01-02 15:04:05", authResp.AuthDetails.ExpireToken); err == nil {
		c.tokenExp = exp.Add(-1 * time.Minute)
	} else {
		c.tokenExp = time.Now().Add(50 * time.Minute)
	}

	return nil
}

func (c *Client) ensureToken(ctx context.Context) error {
	if c.token != "" && time.Now().Before(c.tokenExp) {
		return nil
	}
	return c.authenticate(ctx)
}

func (c *Client) requestOpts() []shipproviders.RequestOption {
	opts := []shipproviders.RequestOption{shipproviders.WithBearer(c.token)}
	if c.secretKey != nil {
		opts = append(opts, shipproviders.WithHeader("secret-key", *c.secretKey))
	}
	return opts
}

func (c *Client) doRequest(ctx context.Context, method, path string, body []byte) ([]byte, error) {
	c.mu.Lock()
	if err := c.ensureToken(ctx); err != nil {
		c.mu.Unlock()
		return nil, err
	}
	opts := c.requestOpts()
	c.mu.Unlock()

	respBody, statusCode, err := c.http.Execute(ctx, method, path, body, opts...)
	if err != nil {
		return nil, err
	}

	if statusCode == http.StatusUnauthorized {
		c.mu.Lock()
		if err := c.authenticate(ctx); err != nil {
			c.mu.Unlock()
			return nil, fmt.Errorf("fez: re-auth after 401: %w", err)
		}
		opts = c.requestOpts()
		c.mu.Unlock()

		respBody, statusCode, err = c.http.Execute(ctx, method, path, body, opts...)
		if err != nil {
			return nil, err
		}
	}

	if statusCode < 200 || statusCode >= 300 {
		return nil, fmt.Errorf("fez: %s %s returned status %d: %s", method, path, statusCode, string(respBody))
	}

	return respBody, nil
}

func (c *Client) Post(ctx context.Context, path string, body []byte) ([]byte, error) {
	return c.doRequest(ctx, http.MethodPost, path, body)
}

func (c *Client) Get(ctx context.Context, path string) ([]byte, error) {
	return c.doRequest(ctx, http.MethodGet, path, nil)
}

func (c *Client) Delete(ctx context.Context, path string, body []byte) ([]byte, error) {
	return c.doRequest(ctx, http.MethodDelete, path, body)
}

// SecretKey returns the organization secret key obtained during authentication.
// Returns empty string if not yet authenticated.
func (c *Client) SecretKey() string {
	if c.secretKey == nil {
		return ""
	}
	return *c.secretKey
}