package shippingproviders

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
)

const defaultMaxResponseBody = 10 << 20 // 10 MB

// ErrorParser extracts a provider-specific error from a non-2xx response body.
type ErrorParser func(statusCode int, body []byte) error

// APIError is a parsed error response from a shipping provider API.
type APIError struct {
	Provider   Name
	StatusCode int
	Message    string
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("%s API error: status %d", e.Provider, e.StatusCode)
}

// HTTPClient is the shared JSON HTTP transport for all shipping providers.
type HTTPClient struct {
	httpClient  *http.Client
	baseURL     string
	name        Name
	log         *slog.Logger
	errorParser ErrorParser
}

type ClientConfig struct {
	Name        Name
	BaseURL     string
	HTTPClient  *http.Client
	Logger      *slog.Logger
	ErrorParser ErrorParser
}

func NewHTTPClient(cfg ClientConfig) *HTTPClient {
	log := cfg.Logger
	if log == nil {
		log = slog.Default()
	}
	client := cfg.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	return &HTTPClient{
		httpClient:  client,
		baseURL:     cfg.BaseURL,
		name:        cfg.Name,
		log:         log,
		errorParser: cfg.ErrorParser,
	}
}

// RequestOption configures a single outbound HTTP request.
type RequestOption func(*http.Request)

func WithBearer(token string) RequestOption {
	return func(r *http.Request) {
		r.Header.Set("Authorization", "Bearer "+token)
	}
}

func WithHeader(key, value string) RequestOption {
	return func(r *http.Request) {
		r.Header.Set(key, value)
	}
}

func (c *HTTPClient) Get(ctx context.Context, path string, opts ...RequestOption) ([]byte, error) {
	body, status, err := c.Execute(ctx, http.MethodGet, path, nil, opts...)
	if err != nil {
		return nil, err
	}
	return body, c.failOnErrorStatus(status, body)
}

func (c *HTTPClient) Post(ctx context.Context, path string, payload any, opts ...RequestOption) ([]byte, error) {
	var body []byte
	var err error
	if payload != nil {
		body, err = json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("%s: marshal payload: %w", c.name, err)
		}
	}
	return c.PostBytes(ctx, path, body, opts...)
}

func (c *HTTPClient) PostBytes(ctx context.Context, path string, body []byte, opts ...RequestOption) ([]byte, error) {
	respBody, status, err := c.Execute(ctx, http.MethodPost, path, body, opts...)
	if err != nil {
		return nil, err
	}
	return respBody, c.failOnErrorStatus(status, respBody)
}

func (c *HTTPClient) Patch(ctx context.Context, path string, payload any, opts ...RequestOption) ([]byte, error) {
	var body []byte
	var err error
	if payload != nil {
		body, err = json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("%s: marshal payload: %w", c.name, err)
		}
	}
	respBody, status, err := c.Execute(ctx, http.MethodPatch, path, body, opts...)
	if err != nil {
		return nil, err
	}
	return respBody, c.failOnErrorStatus(status, respBody)
}

func (c *HTTPClient) Delete(ctx context.Context, path string, body []byte, opts ...RequestOption) ([]byte, error) {
	respBody, status, err := c.Execute(ctx, http.MethodDelete, path, body, opts...)
	if err != nil {
		return nil, err
	}
	return respBody, c.failOnErrorStatus(status, respBody)
}

// Execute performs a request and returns the raw status code. Transport failures
// are returned as errors; non-2xx statuses are left for the caller to handle.
func (c *HTTPClient) Execute(ctx context.Context, method, path string, body []byte, opts ...RequestOption) ([]byte, int, error) {
	url := c.baseURL + path

	c.log.Debug("shipping request",
		"provider", c.name,
		"method", method,
		"url", url,
	)

	var bodyReader io.Reader
	if body != nil {
		bodyReader = bytes.NewReader(body)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, bodyReader)
	if err != nil {
		return nil, 0, fmt.Errorf("%s: create request: %w", c.name, err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, opt := range opts {
		opt(req)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("%s: request failed: %w", c.name, err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, defaultMaxResponseBody))
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("%s: read response: %w", c.name, err)
	}

	return respBody, resp.StatusCode, nil
}

func (c *HTTPClient) failOnErrorStatus(statusCode int, body []byte) error {
	if statusCode >= 200 && statusCode < 300 {
		return nil
	}
	if c.errorParser != nil {
		if err := c.errorParser(statusCode, body); err != nil {
			return err
		}
	}
	errBody := string(body)
	if len(errBody) > 500 {
		errBody = errBody[:500] + "...(truncated)"
	}
	return fmt.Errorf("%s API error: status %d, body: %s", c.name, statusCode, errBody)
}