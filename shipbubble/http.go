package shipbubble

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	shippingproviders "github.com/khoomi/shipping-providers"
)

const defaultBaseURL = "https://api.shipbubble.com/v1"

// ShipbubbleAPIError is a parsed Shipbubble API error response.
type ShipbubbleAPIError = shippingproviders.APIError

type apiClient struct {
	inner  *shippingproviders.HTTPClient
	apiKey string
}

func newAPIClient(apiKey string, hc *http.Client, baseURL string) *apiClient {
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	return &apiClient{
		inner: shippingproviders.NewHTTPClient(shippingproviders.ClientConfig{
			Name:        shippingproviders.NameShipbubble,
			BaseURL:     baseURL,
			HTTPClient:  hc,
			ErrorParser: parseAPIError,
		}),
		apiKey: apiKey,
	}
}

func (c *apiClient) auth() []shippingproviders.RequestOption {
	return []shippingproviders.RequestOption{shippingproviders.WithBearer(c.apiKey)}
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
		return &shippingproviders.APIError{
			Provider:   shippingproviders.NameShipbubble,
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