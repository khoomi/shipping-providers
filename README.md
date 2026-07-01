# shipping-providers

Go client for shipping carriers in Nigeria. [Khoomi](https://khoomi.com) uses it in production.

Shipbubble and FEZ Delivery are included. Each provider exposes **typed request structs** behind its own interface — no shared union `RateRequest`. See [CONTRIBUTING.md](CONTRIBUTING.md) to add another carrier.

## Install

```bash
go get github.com/khoomi/shipping-providers
```

## Quick start

```go
import (
    shippingproviders "github.com/khoomi/shipping-providers"
    "github.com/khoomi/shipping-providers/shipbubble"
)

mgr := shippingproviders.NewManager()
mgr.Register(shipbubble.New(shipbubble.Config{
    APIKey:        os.Getenv("SHIPBUBBLE_API_KEY"),
    WebhookSecret: os.Getenv("SHIPBUBBLE_WEBHOOK_SECRET"),
}))

sb, _ := shipbubble.FromManager(mgr)
rates, err := sb.GetRates(ctx, shipbubble.RatesInput{
    Sender:          shipbubble.AddressInfo{Name: "Shop", Phone: "080...", Address: "Lagos"},
    Recipient:       shipbubble.AddressInfo{Name: "Buyer", Phone: "081...", Address: "Abuja"},
    WeightKG:        2,
    ItemDescription: "order items",
    ValueNaira:      5000,
    Quantity:        1,
})
```

## Using in Khoomi (core-api)

Khoomi pins this module in `go.mod` and wires it through a thin `lib/shipping.Registry`. Services call **typed** providers (`Shipbubble()`, `FEZ()`) — never a union request facade.

### 1. Startup — register providers

`lib/app/application.go` builds the registry at boot from env config:

```go
// lib/app/application.go
func buildShippingRegistry(cfg *ctx.AppConfig, httpClient *http.Client) *shipping.Registry {
    return shipping.BuildRegistry(shipping.BuildConfig{
        ShipbubbleAPIKey:        cfg.Shipbubble.APIKey,
        ShipbubbleWebhookSecret: cfg.Shipbubble.WebhookSecret,
        FEZUserID:               cfg.FEZ.UserID,
        FEZPassword:             cfg.FEZ.Password,
        FEZBaseURL:              cfg.FEZ.BaseURL,
        FEZWebhookSecret:        cfg.FEZ.SecretKey,
        HTTPClient:              httpClient,
    })
}
```

`lib/shipping/registry.go` registers each provider with the module `Manager` and exposes typed accessors:

```go
func (r *Registry) Shipbubble() (shipbubble.Provider, error) {
    return shipbubble.FromManager(r.inner)
}

func (r *Registry) FEZ() (fez.Provider, error) {
    return fez.FromManager(r.inner)
}
```

The registry is injected into `shipment_service`, `cart_service`, and shop shipping via `lib/container/services.go`.

### 2. Checkout — fetch multi-courier rates

At checkout, `shipment_service` builds a domain `models.RateRequest` from cart/shop data, then switches on the seller's shipping service and calls the typed provider. Domain → provider mapping lives in `lib/shipping/adapters.go`:

```go
// services/order/shipping_carrier.go
func fetchModuleMultiRates(ctx context.Context, registry *shipping.Registry,
    service models.ShippingService, req models.RateRequest) (*models.MultiRateResult, error) {
    switch service {
    case models.ShippingServiceShipbubble:
        sb, err := registry.Shipbubble()
        if err != nil { return nil, err }
        result, err := sb.GetRates(ctx, shipping.ShipbubbleRatesFromDomain(req))
        return shipping.MultiRateFromModule(result), err

    case models.ShippingServiceFEZ:
        fp, err := registry.FEZ()
        if err != nil { return nil, err }
        result, err := fp.GetRates(ctx, shipping.FEZRateFromDomain(req))
        return shipping.MultiRateFromModule(result), err
    }
    // ...
}
```

Rate options are cached in Redis keyed by `request_token` + `courier_id`. At order creation, the chosen `ServiceCode`, `CourierID`, and `RequestToken` are stored on `ShopOrder.Carrier`.

### 3. Seller ships — create label

When a seller creates a shipment, Khoomi reads the persisted carrier fields from the order (not the shipping service name):

```go
// services/order/shipment_service.go
case models.ShippingServiceShipbubble:
    sb, _ := ss.registry.Shipbubble()
    r, err := sb.CreateShipment(ctx, shipbubble.CreateLabelInput{
        RequestToken: shopOrder.Carrier.RequestToken,
        ServiceCode:  shopOrder.Carrier.ServiceCode, // courier code, e.g. "gig"
        CourierID:    shopOrder.Carrier.CourierID,
    })

case models.ShippingServiceFEZ:
    fp, _ := ss.registry.FEZ()
    r, err := fp.CreateShipment(ctx, shipping.FEZCreateOrderFromShop(order, shopOrder))
```

`lib/shipping/convert.go` maps module results (`CostKobo`, `ShipmentResult`, `TrackingResult`) into Khoomi domain models.

### 4. Cart preview — FEZ live rates only

The cart page shows estimated shipping per shop. Shipbubble needs full sender/recipient addresses and package dimensions, so Khoomi only calls FEZ live from the cart. Shipbubble rates are calculated at checkout when the buyer's address is known:

```go
// services/cart/cart_service.go
if service == models.ShippingServiceFEZ && self.registry.HasProvider(service) {
    fp, _ := self.registry.FEZ()
    rate, err := fp.GetRate(ctx, fez.RateInput{
        OriginState: item.ShopAddress.State,
        DestState:   destState,
        WeightKG:    weightKG,
    })
    if err == nil {
        opt.Cost = primitives.Kobo(rate.CostKobo)
    }
}
```

### 5. Webhooks — verify and parse in the handler

Webhook handlers receive a typed provider at construction time. They delegate signature verification and payload parsing to the module — no reimplemented HMAC in core-api:

```go
// lib/container/handler_modules.go
sbProvider, _ := runtime.Carrier.Shipbubble()
fezProvider, _ := runtime.Carrier.FEZ()

// handlers/webhook/shipbubble_webhook.go
if !h.provider.ValidateWebhookSignature(body, c.GetHeader("x-ship-signature")) {
    c.JSON(http.StatusUnauthorized, gin.H{"message": "invalid signature"})
    return
}
payload, err := h.provider.ParseWebhook(body)
// → update order status via orderService
```

### Environment variables

| Variable | Provider | Used for |
|----------|----------|----------|
| `SHIPBUBBLE_API_KEY` | Shipbubble | API calls |
| `SHIPBUBBLE_WEBHOOK_SECRET` | Shipbubble | Webhook HMAC (`x-ship-signature`) |
| `FEZ_USER_ID` / `FEZ_PASSWORD` | FEZ | API auth |
| `FEZ_SECRET_KEY` | FEZ | Webhook header (`secret-key`) |

## Included providers

| Provider | Rates | Shipments | Tracking | Webhook |
|----------|-------|-----------|----------|---------|
| Shipbubble | Multi-courier `GetRates` | Label via request token | Yes | HMAC-SHA512 (`x-ship-signature`) |
| FEZ | State/weight cost + ETA | Direct order create | Yes | `secret-key` header |

## Structure

```
shipping-providers/
├── client.go         # shared HTTP transport (Get/Post/Patch/Delete)
├── provider.go       # Provider, ShipmentTracker, ShipmentCanceller
├── types.go          # shared response types (RateResult, ShipmentResult, …)
├── manager.go        # provider registry
├── conversions.go    # weight + ETA helpers
├── shipbubble/       # typed RatesInput, CreateLabelInput
└── fez/              # typed RateInput, CreateOrderInput + token auth
```

## License

[MIT](LICENSE)