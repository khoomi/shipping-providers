package shippingproviders

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHTTPClient_Get_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Fatalf("expected bearer auth, got %q", r.Header.Get("Authorization"))
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	}))
	defer srv.Close()

	client := NewHTTPClient(ClientConfig{
		Name:    NameShipbubble,
		BaseURL: srv.URL,
	})
	body, err := client.Get(context.Background(), "/", WithBearer("test-key"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(body) == 0 {
		t.Fatal("expected response body")
	}
}

func TestHTTPClient_Post_ErrorParser(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"bad request"}`))
	}))
	defer srv.Close()

	client := NewHTTPClient(ClientConfig{
		Name:    NameShipbubble,
		BaseURL: srv.URL,
		ErrorParser: func(statusCode int, body []byte) error {
			var apiErr struct {
				Message string `json:"message"`
			}
			if json.Unmarshal(body, &apiErr) == nil && apiErr.Message != "" {
				return &APIError{
					Provider:   NameShipbubble,
					StatusCode: statusCode,
					Message:    apiErr.Message,
				}
			}
			return nil
		},
	})

	_, err := client.Post(context.Background(), "/", map[string]string{"x": "y"}, WithBearer("k"))
	if err == nil {
		t.Fatal("expected error")
	}
	apiErr, ok := err.(*APIError)
	if !ok || apiErr.Message != "bad request" {
		t.Fatalf("expected parsed APIError, got %v", err)
	}
}