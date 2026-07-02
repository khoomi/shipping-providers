package shipbubble

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	shipproviders "github.com/khoomi/shipproviders"
)

const defaultBaseURL = "https://api.shipbubble.com/v1"

// ShipbubbleAPIError is a parsed Shipbubble API error response.
type ShipbubbleAPIError = shipproviders.APIError

type apiClient struct {
	inner  *shipproviders.HTTPClient
	apiKey string
}

func newAPIClient(apiKey string, hc *http.Client, baseURL string) *apiClient {
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	return &apiClient{
		inner: shipproviders.NewHTTPClient(shipproviders.ClientConfig{
			Name:        shipproviders.NameShipbubble,
			BaseURL:     baseURL,
			HTTPClient:  hc,
			ErrorParser: parseAPIError,
		}),
		apiKey: apiKey,
	}
}

func (c *apiClient) auth() []shipproviders.RequestOption {
	return []shipproviders.RequestOption{shipproviders.WithBearer(c.apiKey)}
}

func (c *apiClient) Post(ctx context.Context, endpoint string, payload any) ([]byte, error) {
	return c.inner.Post(ctx, endpoint, payload, c.auth()...)
}

func (c *apiClient) Get(ctx context.Context, endpoint string) ([]byte, error) {
	return c.inner.Get(ctx, endpoint, c.auth()...)
}

func (c *apiClient) Patch(ctx context.Context, endpoint string, payload any) ([]byte, error) {
	return c.inner.Patch(ctx, endpoint, payload, c.auth()...)
}

func parseAPIError(statusCode int, body []byte) error {
	var apiErr struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &apiErr) == nil && apiErr.Message != "" {
		return &shipproviders.APIError{
			Provider:   shipproviders.NameShipbubble,
			StatusCode: statusCode,
			Message:    apiErr.Message,
		}
	}
	errBody := string(body)
	if len(errBody) > 500 {
		errBody = errBody[:500] + "...(truncated)"
	}
	return fmt.Errorf("shipbubble API error: status %d, body: %s", statusCode, errBody)
}