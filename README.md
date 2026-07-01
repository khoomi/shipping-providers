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

## Using in Khoomi

Khoomi registers providers at startup and resolves them by name at runtime. Application code calls **typed** providers via `FromManager` — not a shared union request type.

### 1. Startup — register providers

Both carriers are registered on a shared `Manager`. Webhook secrets are separate from API keys:

```go
mgr := shippingproviders.NewManager()

mgr.Register(shipbubble.New(shipbubble.Config{
    APIKey:        os.Getenv("SHIPBUBBLE_API_KEY"),
    WebhookSecret: os.Getenv("SHIPBUBBLE_WEBHOOK_SECRET"),
    HTTPClient:    httpClient,
}))
mgr.Register(fez.New(fez.Config{
    UserID:        os.Getenv("FEZ_USER_ID"),
    Password:      os.Getenv("FEZ_PASSWORD"),
    WebhookSecret: os.Getenv("FEZ_SECRET_KEY"),
    HTTPClient:    httpClient,
}))
```

### 2. Checkout — fetch rates

At checkout Khoomi switches on the seller's carrier and builds the matching typed input. Shipbubble needs full addresses and package dimensions; FEZ needs origin/destination state and weight:

```go
switch carrier {
case "shipbubble":
    sb, _ := shipbubble.FromManager(mgr)
    rates, err := sb.GetRates(ctx, shipbubble.RatesInput{
        Sender:    shipbubble.AddressInfo{Name: shopName, Phone: shopPhone, Address: shopAddr},
        Recipient: shipbubble.AddressInfo{Name: buyerName, Phone: buyerPhone, Address: buyerAddr},
        WeightKG:  weightKG,
        LengthCM:  lengthCM, WidthCM: widthCM, HeightCM: heightCM,
        ItemDescription: itemTitle,
        ValueNaira:      orderValueNaira,
        Quantity:        qty,
    })

case "fez":
    fp, _ := fez.FromManager(mgr)
    rates, err := fp.GetRates(ctx, fez.RateInput{
        OriginState: shopState,
        DestState:   buyerState,
        WeightKG:    weightKG,
    })
}
```

The buyer picks a courier option. Khoomi caches the quote in Redis keyed by `request_token` + `courier_id`, then persists `ServiceCode`, `CourierID`, and `RequestToken` on the order.

### 3. Seller ships — create label

When the seller fulfils an order, Khoomi passes the **courier** fields saved at checkout — not the carrier name (`"shipbubble"`):

```go
// Shipbubble — label from a prior rate quote
sb, _ := shipbubble.FromManager(mgr)
result, err := sb.CreateShipment(ctx, shipbubble.CreateLabelInput{
    RequestToken: requestToken,
    ServiceCode:  serviceCode, // e.g. "gig", not "shipbubble"
    CourierID:    courierID,
})

// FEZ — direct order create from shop + buyer details
fp, _ := fez.FromManager(mgr)
result, err := fp.CreateShipment(ctx, fez.CreateOrderInput{
    RecipientName:    buyerName,
    RecipientPhone:   buyerPhone,
    RecipientAddress: buyerAddr,
    RecipientState:   buyerState,
    PickUpState:      shopState,
    PickUpAddress:    shopAddr,
    ItemDescription:  fmt.Sprintf("Order %s", orderNumber),
    UniqueID:         orderNumber + "-" + shopID,
})
```

### 4. Cart preview — FEZ live rates only

The cart shows estimated shipping per shop. Shipbubble needs the buyer's delivery address, so Khoomi only calls FEZ live from the cart (state + weight). Shipbubble rates are quoted at checkout:

```go
fp, _ := fez.FromManager(mgr)
rate, err := fp.GetRate(ctx, fez.RateInput{
    OriginState: shopState,
    DestState:   buyerState, // from session or default
    WeightKG:    weightKG,
})
// rate.CostKobo, rate.MinDays, rate.MaxDays
```

### 5. Webhooks — verify and parse

Webhook handlers receive a typed provider and delegate crypto + parsing to the module:

```go
// Shipbubble
if !sb.ValidateWebhookSignature(body, r.Header.Get("x-ship-signature")) {
    return // 401
}
payload, err := sb.ParseWebhook(body)

// FEZ
if !fp.ValidateWebhookSecret(r.Header.Get("secret-key")) {
    return // 401
}
payload, err := fp.ParseWebhook(body)
// → update order status from payload.Status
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