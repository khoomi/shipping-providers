# Contributing

## New provider

Add a package with a **typed** `Provider` interface. Copy `shipbubble/` or `fez/` and adapt.

### Name

Add a constant in `types.go`:

```go
const (
    NameShipbubble Name = "shipbubble"
    NameFEZ        Name = "fez"
    NameYourCarrier Name = "your_carrier"
)
```

### Package layout

```
yourcarrier/
├── models.go      # API request/response types
├── provider.go    # typed Provider interface + implementation
└── webhook.go     # signature verification + payload parsing
```

Use the root `shipproviders.HTTPClient` for JSON transport. Add provider-specific
auth via `RequestOption` helpers (`WithBearer`, `WithHeader`) or a thin wrapper
(see `shipbubble/http.go` and `fez/client.go`).

### Typed interface

Do **not** add fields to a shared request struct. Each provider defines its own inputs:

```go
type Provider interface {
    shipproviders.Provider
    GetRates(ctx context.Context, req YourRateInput) (*shipproviders.MultiRateResult, error)
    CreateShipment(ctx context.Context, req YourShipmentInput) (*shipproviders.ShipmentResult, error)
    // …
}
```

Register with the manager:

```go
mgr.Register(yourcarrier.New(cfg))
```

Add `FromManager(mgr *shipproviders.Manager)` in your package if the provider is first-class in Khoomi.

### Webhooks

- Verification and payload types live in the provider package.
- HTTP handlers stay in the application (e.g. core-api); they call `ValidateWebhookSignature` / `ParseWebhook` from this module.

### Tests

- Unit tests with `httptest` mock servers.
- Port conversion helpers to the root package when shared.

## Release

Tag semver releases (`v0.1.0`, …). Khoomi services pin explicit versions in `go.mod`.