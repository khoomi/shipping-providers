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

	shipproviders "github.com/khoomi/shipproviders"
)

const rateCacheTTL = 30 * time.Minute

// Provider is the typed FEZ shipping provider contract.
type Provider interface {
	shipproviders.Provider
	shipproviders.ShipmentTracker
	shipproviders.ShipmentCanceller

	GetRate(ctx context.Context, req RateInput) (*shipproviders.RateResult, error)
	GetRates(ctx context.Context, req RateInput) (*shipproviders.MultiRateResult, error)
	CreateShipment(ctx context.Context, req CreateOrderInput) (*shipproviders.ShipmentResult, error)
	GetCouriers(ctx context.Context) ([]shipproviders.CourierInfo, error)
	ValidateWebhookSignature(ctx context.Context, orderNumber, status, timestamp, signature string) error
	ParseWebhook(payload []byte) (*WebhookPayload, error)
}

// Config holds FEZ provider configuration.
type Config struct {
	UserID     string
	Password   string
	BaseURL    string
	HTTPClient *http.Client
	Logger     *slog.Logger
}

type cachedRate struct {
	result *shipproviders.RateResult
	expiry time.Time
}

type provider struct {
	http      *shipproviders.HTTPClient
	userID    string
	password  string
	secretKey *string
	log       *slog.Logger
	mu        sync.Mutex
	token     string
	tokenExp  time.Time
	rateCache sync.Map
}

// New creates a FEZ provider backed by the FEZ Delivery API.
func New(cfg Config) Provider {
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	baseURL := cfg.BaseURL
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	return &provider{
		http: shipproviders.NewHTTPClient(shipproviders.ClientConfig{
			Name:       shipproviders.NameFEZ,
			BaseURL:    baseURL,
			HTTPClient: httpClient,
			Logger:     logger,
		}),
		userID:   cfg.UserID,
		password: cfg.Password,
		log:      logger,
	}
}

func (p *provider) authenticate(ctx context.Context) error {
	body, err := json.Marshal(AuthRequest{
		UserID:   p.userID,
		Password: p.password,
	})
	if err != nil {
		return fmt.Errorf("fez: marshal auth request: %w", err)
	}

	respBody, status, err := p.http.Execute(ctx, http.MethodPost, "/user/authenticate", body)
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return fmt.Errorf("fez: auth returned status %d: %s", status, string(respBody))
	}

	if p.log != nil {
		p.log.Debug("fez: auth response", "body", string(respBody))
	}

	var authResp AuthResponse
	if err := json.Unmarshal(respBody, &authResp); err != nil {
		return fmt.Errorf("fez: decode auth response: %w", err)
	}

	p.token = authResp.AuthDetails.AuthToken
	p.secretKey = &authResp.OrgDetails.SecretKey

	if *p.secretKey == "" {
		return fmt.Errorf("fez: auth response has empty secretKey")
	}

	if p.log != nil {
		p.log.Info("fez: authenticated",
			"token_len", len(p.token),
			"secret_key_len", len(*p.secretKey),
			"expires", authResp.AuthDetails.ExpireToken,
		)
	}

	if exp, err := time.Parse("2006-01-02 15:04:05", authResp.AuthDetails.ExpireToken); err == nil {
		p.tokenExp = exp.Add(-1 * time.Minute)
	} else {
		p.tokenExp = time.Now().Add(50 * time.Minute)
	}

	return nil
}

func (p *provider) ensureToken(ctx context.Context) error {
	if p.token != "" && time.Now().Before(p.tokenExp) {
		return nil
	}
	return p.authenticate(ctx)
}

func (p *provider) requestOpts() []shipproviders.RequestOption {
	opts := []shipproviders.RequestOption{shipproviders.WithBearer(p.token)}
	if p.secretKey != nil {
		opts = append(opts, shipproviders.WithHeader("secret-key", *p.secretKey))
	}
	return opts
}

func (p *provider) doRequest(ctx context.Context, method, path string, body []byte) ([]byte, error) {
	p.mu.Lock()
	if err := p.ensureToken(ctx); err != nil {
		p.mu.Unlock()
		return nil, err
	}
	opts := p.requestOpts()
	p.mu.Unlock()

	respBody, statusCode, err := p.http.Execute(ctx, method, path, body, opts...)
	if err != nil {
		return nil, err
	}

	if statusCode == http.StatusUnauthorized {
		p.mu.Lock()
		if err := p.authenticate(ctx); err != nil {
			p.mu.Unlock()
			return nil, fmt.Errorf("fez: re-auth after 401: %w", err)
		}
		opts = p.requestOpts()
		p.mu.Unlock()

		respBody, statusCode, err = p.http.Execute(ctx, method, path, body, opts...)
		if err != nil {
			return nil, err
		}
	}

	if statusCode < 200 || statusCode >= 300 {
		return nil, fmt.Errorf("fez: %s %s returned status %d: %s", method, path, statusCode, string(respBody))
	}

	return respBody, nil
}

func (p *provider) Name() shipproviders.Name {
	return shipproviders.NameFEZ
}

func rateCacheKey(origin, dest string, weight int) string {
	return origin + ":" + dest + ":" + fmt.Sprintf("%d", weight)
}

// GetRate returns a single rate estimate for FEZ delivery.
func (p *provider) GetRate(ctx context.Context, req RateInput) (*shipproviders.RateResult, error) {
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

	costBody, err := p.doRequest(ctx, http.MethodPost, "/order/cost", costReq)
	if err != nil {
		return nil, fmt.Errorf("fez: get cost: %w", err)
	}

	var costResp CostResponse
	if err := json.Unmarshal(costBody, &costResp); err != nil {
		return nil, fmt.Errorf("fez: decode cost response: %w", err)
	}

	costKobo := shipproviders.KoboFromNaira(costResp.TotalCost)

	etaReq, err := json.Marshal(DeliveryTimeRequest{
		DeliveryType: "local",
		PickUpState:  req.OriginState,
		DropOffState: req.DestState,
	})
	if err != nil {
		return nil, fmt.Errorf("fez: marshal eta request: %w", err)
	}

	minDays, maxDays := 3, 7
	etaBody, err := p.doRequest(ctx, http.MethodPost, "/delivery-time-estimate", etaReq)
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
			minDays, maxDays = shipproviders.ParseETAString(etaResp.Data.ETA)
		}
	}

	result := &shipproviders.RateResult{
		CostKobo: costKobo,
		MinDays:  minDays,
		MaxDays:  maxDays,
	}
	p.rateCache.Store(key, &cachedRate{result: result, expiry: time.Now().Add(rateCacheTTL)})
	return result, nil
}

// GetRates returns available rate options for FEZ delivery.
func (p *provider) GetRates(ctx context.Context, req RateInput) (*shipproviders.MultiRateResult, error) {
	rate, err := p.GetRate(ctx, req)
	if err != nil {
		return nil, err
	}

	option := shipproviders.RateOption{
		CourierID:   "fez",
		CourierName: "FEZ Delivery",
		ServiceCode: "fez",
		ServiceType: shipproviders.ServiceTypePickup,
		CostKobo:    rate.CostKobo,
		MinDays:     rate.MinDays,
		MaxDays:     rate.MaxDays,
	}

	return &shipproviders.MultiRateResult{
		RequestToken: generateToken(),
		Options:      []shipproviders.RateOption{option},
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
func (p *provider) CreateShipment(ctx context.Context, req CreateOrderInput) (*shipproviders.ShipmentResult, error) {
	item := CreateOrderItem{
		RecipientName:    req.RecipientName,
		RecipientPhone:   req.RecipientPhone,
		RecipientEmail:   req.RecipientEmail,
		RecipientAddress: req.RecipientAddress,
		RecipientState:   req.RecipientState,
		PickUpState:      req.PickUpState,
		PickUpAddress:    req.PickUpAddress,
		SenderName:       req.SenderName,
		SenderAddress:    req.SenderAddress,
		SenderPhone:      req.SenderPhone,
		ItemDescription:  req.ItemDescription,
		ValueOfItem:      req.ValueOfItem,
		Weight:           req.Weight,
		UniqueID:         req.UniqueID,
		BatchID:          req.BatchID,
	}
	if req.ThirdParty {
		item.ThirdParty = "true"
	}

	body, err := json.Marshal([]CreateOrderItem{item})
	if err != nil {
		return nil, fmt.Errorf("fez: marshal create order: %w", err)
	}

	respBody, err := p.doRequest(ctx, http.MethodPost, "/order", body)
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

	return &shipproviders.ShipmentResult{
		OrderID:        orderNo,
		TrackingNumber: orderNo,
		CarrierName:    "FEZ Delivery",
	}, nil
}

// TrackShipment retrieves tracking information for a FEZ order.
func (p *provider) TrackShipment(ctx context.Context, orderID string) (*shipproviders.TrackingResult, error) {
	respBody, err := p.doRequest(ctx, http.MethodGet, "/order/track/"+orderID, nil)
	if err != nil {
		return nil, fmt.Errorf("fez: track order: %w", err)
	}

	var trackResp TrackResponse
	if err := json.Unmarshal(respBody, &trackResp); err != nil {
		return nil, fmt.Errorf("fez: decode track response: %w", err)
	}

	trackingEvents := make([]shipproviders.TrackingEvent, len(trackResp.History))
	for i, h := range trackResp.History {
		trackingEvents[i] = shipproviders.TrackingEvent{
			Status:      shipproviders.ParseStatus(h.OrderStatus),
			Description: h.StatusDescription,
			Timestamp:   h.StatusCreationDate,
		}
	}

	return &shipproviders.TrackingResult{
		Status:  shipproviders.ParseStatus(trackResp.Order.OrderStatus),
		History: trackingEvents,
	}, nil
}

// CancelShipment cancels a FEZ delivery order.
func (p *provider) CancelShipment(ctx context.Context, orderID string) error {
	body, err := json.Marshal(DeleteOrderRequest{OrderNo: orderID})
	if err != nil {
		return fmt.Errorf("fez: marshal delete request: %w", err)
	}

	_, err = p.doRequest(ctx, http.MethodDelete, "/order", body)
	if err != nil {
		return fmt.Errorf("fez: cancel order: %w", err)
	}
	return nil
}

// GetCouriers returns static courier info for FEZ Delivery.
func (p *provider) GetCouriers(_ context.Context) ([]shipproviders.CourierInfo, error) {
	return []shipproviders.CourierInfo{
		{
			Name:        "FEZ Delivery",
			ServiceCode: "fez",
			Domestic:    true,
			Status:      shipproviders.Status("Operational"),
		},
	}, nil
}
