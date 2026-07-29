package fez

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"
)

// ValidateWebhookSignature verifies the HMAC-SHA256 signature of a FEZ webhook.
// The signature is HMAC-SHA256(orderNumber + status + timestamp) signed with
// the org secret key obtained during authentication.
func (p *provider) ValidateWebhookSignature(ctx context.Context, orderNumber, status, timestamp, signature string) error {
	if p.secretKey == nil || p.tokenExp.Before(time.Now()) {
		if err := p.ensureToken(ctx); err != nil {
			return err
		}
	}

	mac := hmac.New(sha256.New, []byte(*p.secretKey))
	payload := orderNumber + status + timestamp
	mac.Write([]byte(payload))
	expected := hex.EncodeToString(mac.Sum(nil))

	if p.log != nil {
		p.log.Debug("fez webhook signature check",
			"order_number", orderNumber,
			"status", status,
			"timestamp", timestamp,
			"payload_for_hmac", payload,
			"expected", expected,
			"got", signature,
		)
	}

	if hmac.Equal([]byte(expected), []byte(signature)) {
		return nil
	}

	return fmt.Errorf("got %s expected %s", signature, expected)
}

// ParseWebhook unmarshals a FEZ webhook payload.
func (p *provider) ParseWebhook(payload []byte) (*WebhookPayload, error) {
	var wp WebhookPayload
	if err := json.Unmarshal(payload, &wp); err != nil {
		return nil, fmt.Errorf("fez: parse webhook: %w", err)
	}
	return &wp, nil
}
