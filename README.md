# shipping-providers

Go client for shipping carriers in Nigeria. [Khoomi](https://khoomi.com) uses it in production.

Shipbubble and FEZ Delivery are included. Each provider exposes **typed request structs** behind its own interface — no shared union `RateRequest`. See [CONTRIBUTING.md](CONTRIBUTING.md) to add another carrier.

## Install

```bash
go get github.com/khoomi/shipping-providers
```

## Example

```go
import (
    shippingproviders "github.com/khoomi/shipping-providers"
    "github.com/khoomi/shipping-providers/shipbubble"
    "github.com/khoomi/shipping-providers/fez"
)

mgr := shippingproviders.NewManager()
mgr.Register(shipbubble.New(shipbubble.Config{
    APIKey:        os.Getenv("SHIPBUBBLE_API_KEY"),
    WebhookSecret: os.Getenv("SHIPBUBBLE_WEBHOOK_SECRET"),
}))
mgr.Register(fez.New(fez.Config{
    UserID:        os.Getenv("FEZ_USER_ID"),
    Password:      os.Getenv("FEZ_PASSWORD"),
    WebhookSecret: os.Getenv("FEZ_WEBHOOK_SECRET"),
}))

sb, _ := shipbubble.FromManager(mgr)
rates, err := sb.FetchRates(ctx, shipbubble.RatesInput{
    Sender:    shipbubble.AddressInfo{Name: "Shop", Phone: "080...", Address: "Lagos"},
    Recipient: shipbubble.AddressInfo{Name: "Buyer", Phone: "081...", Address: "Abuja"},
    WeightKG:  2,
    ItemDescription: "order items",
    ValueNaira: 5000,
    Quantity: 1,
})
```

## Included providers

| Provider | Rates | Shipments | Tracking | Webhook |
|----------|-------|-----------|----------|---------|
| Shipbubble | Multi-courier `FetchRates` | Label via request token | Yes | HMAC-SHA512 (`x-ship-signature`) |
| FEZ | State/weight cost + ETA | Direct order create | Yes | `secret-key` header |

## Structure

```
shipping-providers/
├── types.go          # shared response types (RateResult, ShipmentResult, …)
├── manager.go        # provider registry
├── shipbubble/manager.go  # shipbubble.FromManager(mgr)
├── fez/manager.go         # fez.FromManager(mgr)
├── conversions.go    # weight + ETA helpers
├── shipbubble/       # typed RatesInput, CreateLabelInput
└── fez/              # typed RateInput, CreateOrderInput
```

## License

[MIT](LICENSE)