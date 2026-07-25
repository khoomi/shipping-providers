package fez

import "encoding/json"

// ValidateWebhookSecret reports whether the provided header value matches the FEZ org secret key
// obtained during authentication.
func (p *provider) ValidateWebhookSecret(headerValue string) bool {
	if headerValue == "" {
		return false
	}
	secret := ""
	if p.secretKey != nil {
		secret = *p.secretKey
	}
	return secret != "" && headerValue == secret
}

// ParseWebhook unmarshals a FEZ webhook payload.
func (p *provider) ParseWebhook(payload []byte) (*WebhookPayload, error) {
	var wp WebhookPayload
	if err := json.Unmarshal(payload, &wp); err != nil {
		return nil, err
	}
	return &wp, nil
}
