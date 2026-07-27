package shipbubble

import (
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
)

func (p *provider) ValidateWebhookSignature(ctx context.Context, payload []byte, signature string) error {
	if p.webhookSecret == "" || signature == "" {
		return errors.New("empty webhookSecret or signture")
	}

	mac := hmac.New(sha512.New, []byte(p.webhookSecret))
	mac.Write(payload)
	expected := hex.EncodeToString(mac.Sum(nil))
	if hmac.Equal([]byte(expected), []byte(signature)) {
		return nil
	}

	return fmt.Errorf("got %s expected %s", signature, expected)
}

func (p *provider) ParseWebhook(payload []byte) (*WebhookPayload, error) {
	var webhook WebhookPayload
	if err := json.Unmarshal(payload, &webhook); err != nil {
		return nil, fmt.Errorf("failed to parse shipbubble webhook: %w", err)
	}
	return &webhook, nil
}
