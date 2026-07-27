package shipbubble

import (
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"testing"
)

func TestValidateWebhookSignature_Valid(t *testing.T) {
	secret := "my-webhook-secret"
	body := []byte(`{"event":"shipment.status.changed","order_id":"ord-1"}`)

	mac := hmac.New(sha512.New, []byte(secret))
	mac.Write(body)
	sig := hex.EncodeToString(mac.Sum(nil))

	p := New(Config{APIKey: "test", WebhookSecret: secret}).(*provider)
	if p.ValidateWebhookSignature(context.Background(), body, sig) != nil {
		t.Fatal("valid signature should verify")
	}
}

func TestValidateWebhookSignature_Invalid(t *testing.T) {
	secret := "my-webhook-secret"
	body := []byte(`{"event":"test"}`)

	p := New(Config{APIKey: "test", WebhookSecret: secret}).(*provider)
	if p.ValidateWebhookSignature(context.Background(), body, "invalid-signature") == nil {
		t.Fatal("invalid signature should not verify")
	}
}

func TestValidateWebhookSignature_EmptySecret(t *testing.T) {
	p := New(Config{APIKey: "test"}).(*provider)
	if p.ValidateWebhookSignature(context.Background(), []byte(`{}`), "sig") == nil {
		t.Fatal("empty secret should not verify")
	}
}

func TestValidateWebhookSignature_EmptySignature(t *testing.T) {
	p := New(Config{APIKey: "test", WebhookSecret: "secret"}).(*provider)
	if p.ValidateWebhookSignature(context.Background(), []byte(`{}`), "") == nil {
		t.Fatal("empty signature should not verify")
	}
}

func TestParseWebhook_Valid(t *testing.T) {
	payload := []byte(`{
		"event": "shipment.status.changed",
		"order_id": "ord-123",
		"status": "delivered"
	}`)

	p := New(Config{APIKey: "test"})
	got, err := p.ParseWebhook(payload)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Event != "shipment.status.changed" {
		t.Fatalf("event %q, want shipment.status.changed", got.Event)
	}
	if got.OrderID != "ord-123" {
		t.Fatalf("order_id %q, want ord-123", got.OrderID)
	}
	if got.Status != "delivered" {
		t.Fatalf("status %q, want delivered", got.Status)
	}
}

func TestParseWebhook_InvalidJSON(t *testing.T) {
	p := New(Config{APIKey: "test"})
	_, err := p.ParseWebhook([]byte(`{invalid`))
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}
