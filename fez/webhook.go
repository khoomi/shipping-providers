package fez

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

// ValidateWebhookSignature verifies the HMAC-SHA256 signature of a FEZ webhook.
// The signature is HMAC-SHA256(orderNumber + status + timestamp) signed with
// the org secret key obtained during authentication.
func (p *provider) ValidateWebhookSignature(orderNumber, status, timestamp, signature string) bool {
	if p.secretKey == nil || *p.secretKey == "" || signature == "" {
		return false
	}

	mac := hmac.New(sha256.New, []byte(*p.secretKey))
	mac.Write([]byte(orderNumber + status + timestamp))
	expected := hex.EncodeToString(mac.Sum(nil))

	return hmac.Equal([]byte(expected), []byte(signature))
}

// ParseWebhook unmarshals a FEZ webhook payload.
func (p *provider) ParseWebhook(payload []byte) (*WebhookPayload, error) {
	var wp WebhookPayload
	if err := json.Unmarshal(payload, &wp); err != nil {
		return nil, fmt.Errorf("fez: parse webhook: %w", err)
	}
	return &wp, nil
}
