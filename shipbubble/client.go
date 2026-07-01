package shipbubble

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

const defaultBaseURL = "https://api.shipbubble.com/v1"

// ShipbubbleAPIError represents a parsed error response from the Shipbubble API.
type ShipbubbleAPIError struct {
	StatusCode int
	Message    string
}

func (e *ShipbubbleAPIError) Error() string {
	return e.Message
}

type Client struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

func newClient(apiKey string, httpClient *http.Client, baseURL string) *Client {
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	return &Client{
		baseURL:    baseURL,
		apiKey:     apiKey,
		httpClient: httpClient,
	}
}

func (c *Client) doRequest(ctx context.Context, method, endpoint string, payload any) ([]byte, error) {
	url := c.baseURL + endpoint

	var reqBody io.Reader
	if payload != nil {
		jsonData, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal payload: %w", err)
		}
		reqBody = bytes.NewBuffer(jsonData)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("shipbubble request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	const maxResponseBody = 10 << 20 // 10 MB
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody))
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var apiErr struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(body, &apiErr) == nil && apiErr.Message != "" {
			return nil, &ShipbubbleAPIError{
				StatusCode: resp.StatusCode,
				Message:    apiErr.Message,
			}
		}
		errBody := string(body)
		if len(errBody) > 500 {
			errBody = errBody[:500] + "...(truncated)"
		}
		return nil, fmt.Errorf("shipbubble API error: status %d, body: %s", resp.StatusCode, errBody)
	}

	return body, nil
}

func (c *Client) Post(ctx context.Context, endpoint string, payload any) ([]byte, error) {
	return c.doRequest(ctx, "POST", endpoint, payload)
}

func (c *Client) Get(ctx context.Context, endpoint string) ([]byte, error) {
	return c.doRequest(ctx, "GET", endpoint, nil)
}

func (c *Client) Patch(ctx context.Context, endpoint string, payload any) ([]byte, error) {
	return c.doRequest(ctx, "PATCH", endpoint, payload)
}