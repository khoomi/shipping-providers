package fez

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	shippingproviders "github.com/khoomi/shipping-providers"
)

const rateCacheTTL = 30 * time.Minute

// Provider is the typed FEZ shipping provider contract.
type Provider interface {
	shippingproviders.Provider
	GetRate(ctx context.Context, req RateInput) (*shippingproviders.RateResult, error)
	GetRates(ctx context.Context, req RateInput) (*shippingproviders.MultiRateResult, error)
	CreateShipment(ctx context.Context, req CreateOrderInput) (*shippingproviders.ShipmentResult, error)
	TrackShipment(ctx context.Context, orderID string) (*shippingproviders.TrackingResult, error)
	CancelShipment(ctx context.Context, orderID string) error
	GetCouriers(ctx context.Context) ([]shippingproviders.CourierInfo, error)
	ValidateWebhookSecret(headerValue string) bool
	ParseWebhook(payload []byte) (*WebhookPayload, error)
}

// Config holds FEZ provider configuration.
type Config struct {
	UserID        string
	Password      string
	BaseURL       string
	WebhookSecret string
	HTTPClient    *http.Client
	Logger        *slog.Logger
}

type cachedRate struct {
	result *shippingproviders.RateResult
	expiry time.Time
}

type provider struct {
	client        *Client
	webhookSecret string
	log           *slog.Logger
	rateCache     sync.Map
}

// New creates a FEZ provider backed by the FEZ Delivery API.
func New(cfg Config) Provider {
	return &provider{
		client:        newClient(cfg.UserID, cfg.Password, cfg.BaseURL, cfg.HTTPClient, cfg.Logger),
		webhookSecret: cfg.WebhookSecret,
		log:           cfg.Logger,
	}
}

// AsProvider returns the base shipping provider interface for registry use.
func AsProvider(p Provider) shippingproviders.Provider {
	return p
}

func (p *provider) Name() shippingproviders.Name {
	return shippingproviders.NameFEZ
}

func rateCacheKey(origin, dest string, weight int) string {
	return origin + ":" + dest + ":" + fmt.Sprintf("%d", weight)
}

// GetRate returns a single rate estimate for FEZ delivery.
func (p *provider) GetRate(ctx context.Context, req RateInput) (*shippingproviders.RateResult, error) {
	key := rateCacheKey(req.OriginState, req.DestState, req.WeightKG)
	if cached, ok := p.rateCache.Load(key); ok {
		if entry := cached.(*cachedRate); time.Now().Before(entry.expiry) {
			return entry.result, nil
		}
		p.rateCache.Delete(key)
	}

	costReq, err := json.Marshal(CostRequest{
		State:       req.DestState,
		PickUpState: req.OriginState,
		Weight:      req.WeightKG,
	})
	if err != nil {
		return nil, fmt.Errorf("fez: marshal cost request: %w", err)
	}

	costBody, err := p.client.Post(ctx, "/order/cost", costReq)
	if err != nil {
		return nil, fmt.Errorf("fez: get cost: %w", err)
	}

	var costResp CostResponse
	if err := json.Unmarshal(costBody, &costResp); err != nil {
		return nil, fmt.Errorf("fez: decode cost response: %w", err)
	}

	costKobo := shippingproviders.KoboFromNaira(costResp.TotalCost)

	etaReq, err := json.Marshal(DeliveryTimeRequest{
		DeliveryType: "local",
		PickUpState:  req.OriginState,
		DropOffState: req.DestState,
	})
	if err != nil {
		return nil, fmt.Errorf("fez: marshal eta request: %w", err)
	}

	minDays, maxDays := 3, 7
	etaBody, err := p.client.Post(ctx, "/delivery-time-estimate", etaReq)
	if err != nil {
		if p.log != nil {
			p.log.Warn("fez: eta request failed, using defaults", "error", err)
		}
	} else {
		var etaResp DeliveryTimeResponse
		if err := json.Unmarshal(etaBody, &etaResp); err != nil {
			if p.log != nil {
				p.log.Warn("fez: decode eta response failed, using defaults", "error", err)
			}
		} else {
			minDays, maxDays = shippingproviders.ParseETAString(etaResp.Data.ETA)
		}
	}

	result := &shippingproviders.RateResult{
		CostKobo: costKobo,
		MinDays:  minDays,
		MaxDays:  maxDays,
	}
	p.rateCache.Store(key, &cachedRate{result: result, expiry: time.Now().Add(rateCacheTTL)})
	return result, nil
}

// GetRates returns available rate options for FEZ delivery.
func (p *provider) GetRates(ctx context.Context, req RateInput) (*shippingproviders.MultiRateResult, error) {
	rate, err := p.GetRate(ctx, req)
	if err != nil {
		return nil, err
	}

	option := shippingproviders.RateOption{
		CourierID:   "fez",
		CourierName: "FEZ Delivery",
		ServiceCode: "fez",
		ServiceType: shippingproviders.ServiceTypePickup,
		CostNaira:   rate.CostKobo.ToNaira(),
		MinDays:     rate.MinDays,
		MaxDays:     rate.MaxDays,
	}

	return &shippingproviders.MultiRateResult{
		RequestToken: generateToken(),
		Options:      []shippingproviders.RateOption{option},
		Cheapest:     &option,
		Fastest:      &option,
	}, nil
}

func generateToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return "fez_" + hex.EncodeToString(b)
}

// CreateShipment creates a FEZ delivery order.
func (p *provider) CreateShipment(ctx context.Context, req CreateOrderInput) (*shippingproviders.ShipmentResult, error) {
	item := CreateOrderItem{
		RecipientName:    req.RecipientName,
		RecipientPhone:   req.RecipientPhone,
		RecipientEmail:   req.RecipientEmail,
		RecipientAddress: req.RecipientAddress,
		RecipientState:   req.RecipientState,
		PickUpState:      req.PickUpState,
		PickUpAddress:    req.PickUpAddress,
		ItemDescription:  req.ItemDescription,
		ValueOfItem:      req.ValueOfItem,
		Weight:           req.Weight,
		UniqueID:         req.UniqueID,
		BatchID:          req.BatchID,
	}

	body, err := json.Marshal([]CreateOrderItem{item})
	if err != nil {
		return nil, fmt.Errorf("fez: marshal create order: %w", err)
	}

	respBody, err := p.client.Post(ctx, "/order", body)
	if err != nil {
		return nil, fmt.Errorf("fez: create order: %w", err)
	}

	var orderResp CreateOrderResponse
	if err := json.Unmarshal(respBody, &orderResp); err != nil {
		return nil, fmt.Errorf("fez: decode create order response: %w", err)
	}

	var orderNo string
	for _, v := range orderResp.OrderNos {
		orderNo = v
		break
	}
	if orderNo == "" {
		return nil, fmt.Errorf("fez: no order number in response")
	}

	return &shippingproviders.ShipmentResult{
		OrderID:        orderNo,
		TrackingNumber: orderNo,
		CarrierName:    "FEZ Delivery",
	}, nil
}

// TrackShipment retrieves tracking information for a FEZ order.
func (p *provider) TrackShipment(ctx context.Context, orderID string) (*shippingproviders.TrackingResult, error) {
	respBody, err := p.client.Get(ctx, "/order/track/"+orderID)
	if err != nil {
		return nil, fmt.Errorf("fez: track order: %w", err)
	}

	var trackResp TrackResponse
	if err := json.Unmarshal(respBody, &trackResp); err != nil {
		return nil, fmt.Errorf("fez: decode track response: %w", err)
	}

	events := make([]shippingproviders.TrackingEvent, len(trackResp.History))
	for i, h := range trackResp.History {
		events[i] = shippingproviders.TrackingEvent{
			Status:      h.OrderStatus,
			Description: h.StatusDescription,
			Timestamp:   h.StatusCreationDate,
		}
	}

	return &shippingproviders.TrackingResult{
		Status:  trackResp.Order.OrderStatus,
		History: events,
	}, nil
}

// CancelShipment cancels a FEZ delivery order.
func (p *provider) CancelShipment(ctx context.Context, orderID string) error {
	body, err := json.Marshal(DeleteOrderRequest{OrderNo: orderID})
	if err != nil {
		return fmt.Errorf("fez: marshal delete request: %w", err)
	}

	_, err = p.client.Delete(ctx, "/order", body)
	if err != nil {
		return fmt.Errorf("fez: cancel order: %w", err)
	}
	return nil
}

// GetCouriers returns static courier info for FEZ Delivery.
func (p *provider) GetCouriers(_ context.Context) ([]shippingproviders.CourierInfo, error) {
	return []shippingproviders.CourierInfo{
		{
			Name:        "FEZ Delivery",
			ServiceCode: "fez",
			Domestic:    true,
			Status:      "Operational",
		},
	}, nil
}