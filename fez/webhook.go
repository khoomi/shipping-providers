package fez

import "encoding/json"

// ValidateWebhookSecret reports whether the provided header value matches the
// configured webhook secret. When no secret is configured, any value is accepted.
func (p *provider) ValidateWebhookSecret(headerValue string) bool {
	if p.webhookSecret == "" {
		return true
	}
	return headerValue == p.webhookSecret
}

// ParseWebhook unmarshals a FEZ webhook payload.
func (p *provider) ParseWebhook(payload []byte) (*WebhookPayload, error) {
	var wp WebhookPayload
	if err := json.Unmarshal(payload, &wp); err != nil {
		return nil, err
	}
	return &wp, nil
}