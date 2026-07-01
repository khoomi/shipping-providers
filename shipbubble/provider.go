package shipbubble

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	shippingproviders "github.com/khoomi/shipping-providers"
)

const (
	addrCacheTTL     = 24 * time.Hour
	addrCacheMaxSize = 10000
)

// Provider is the typed Shipbubble provider contract.
type Provider interface {
	shippingproviders.Provider
	GetRate(ctx context.Context, req RatesInput) (*shippingproviders.RateResult, error)
	FetchRates(ctx context.Context, req RatesInput) (*shippingproviders.MultiRateResult, error)
	CreateShipment(ctx context.Context, req CreateLabelInput) (*shippingproviders.ShipmentResult, error)
	TrackShipment(ctx context.Context, orderID string) (*shippingproviders.TrackingResult, error)
	CancelShipment(ctx context.Context, orderID string) error
	GetCouriers(ctx context.Context) ([]shippingproviders.CourierInfo, error)
	ValidateWebhookSignature(payload []byte, signature string) bool
	ParseWebhook(payload []byte) (*WebhookPayload, error)
}

type RatesInput struct {
	Sender, Recipient AddressInfo
	WeightKG          int
	ItemDescription   string
	ValueNaira        float64
	Quantity          int
	LengthCM, WidthCM, HeightCM float64
	ServiceCode       string // optional
}

type AddressInfo struct {
	Name, Email, Phone, Address string
}

type CreateLabelInput struct {
	RequestToken, ServiceCode, CourierID string
}

type Config struct {
	APIKey        string
	HTTPClient    *http.Client
	WebhookSecret string
	Logger        *slog.Logger
	BaseURL       string // optional
}

type provider struct {
	client        *apiClient
	webhookSecret string
	logger        *slog.Logger

	addrMu    sync.Mutex
	addrCache map[string]addrCacheEntry

	catOnce sync.Once
	catID   int
	catErr  error
}

type addrCacheEntry struct {
	code   int
	expiry time.Time
}

// New constructs a Shipbubble provider.
func New(cfg Config) Provider {
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = http.DefaultClient
	}

	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}

	return &provider{
		client:        newAPIClient(cfg.APIKey, httpClient, cfg.BaseURL),
		webhookSecret: cfg.WebhookSecret,
		logger:        logger,
		addrCache:     make(map[string]addrCacheEntry),
	}
}

// AsProvider narrows a generic provider to the typed Shipbubble interface.
func AsProvider(p shippingproviders.Provider) (Provider, error) {
	if p == nil {
		return nil, fmt.Errorf("provider is nil")
	}
	sb, ok := p.(Provider)
	if !ok {
		return nil, fmt.Errorf("provider %q is not a shipbubble provider", p.Name())
	}
	return sb, nil
}

func (p *provider) Name() shippingproviders.Name {
	return shippingproviders.NameShipbubble
}

func (p *provider) GetRate(ctx context.Context, req RatesInput) (*shippingproviders.RateResult, error) {
	rates, err := p.FetchRates(ctx, req)
	if err != nil {
		return nil, err
	}

	if rates.Cheapest == nil && len(rates.Options) == 0 {
		return nil, fmt.Errorf("no shipping rates available")
	}

	pick := rates.Cheapest
	if pick == nil {
		pick = &rates.Options[0]
	}

	return &shippingproviders.RateResult{
		CostKobo: shippingproviders.KoboFromNaira(pick.CostNaira),
		MinDays:  pick.MinDays,
		MaxDays:  pick.MaxDays,
	}, nil
}

func (p *provider) FetchRates(ctx context.Context, req RatesInput) (*shippingproviders.MultiRateResult, error) {
	senderCode, err := p.validateAddress(ctx, req.Sender)
	if err != nil {
		return nil, fmt.Errorf("sender address validation failed: %w", err)
	}

	p.logger.Info("Shipbubble: sender address validated", "code", senderCode)

	receiverCode, err := p.validateAddress(ctx, req.Recipient)
	if err != nil {
		return nil, fmt.Errorf("receiver address validation failed: %w", err)
	}

	p.logger.Info("Shipbubble: receiver address validated", "code", receiverCode)

	pickupDate := time.Now().Add(24 * time.Hour).Format("2006-01-02")

	categoryID, err := p.getCategoryID(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get package category: %w", err)
	}

	weightKG := req.WeightKG
	if weightKG < 1 {
		weightKG = 1
	}

	quantity := req.Quantity
	if quantity < 1 {
		quantity = 1
	}

	ratesReq := FetchRatesRequest{
		SenderAddressCode:   senderCode,
		ReceiverAddressCode: receiverCode,
		PickupDate:          pickupDate,
		CategoryID:          categoryID,
		PackageItems: []PackageItem{
			{
				Name:        req.ItemDescription,
				Description: req.ItemDescription,
				UnitWeight:  strconv.Itoa(weightKG),
				UnitAmount:  strconv.FormatFloat(req.ValueNaira, 'f', 2, 64),
				Quantity:    strconv.Itoa(quantity),
			},
		},
		PackageDimension: PackageDimension{
			Length: req.LengthCM,
			Width:  req.WidthCM,
			Height: req.HeightCM,
		},
	}

	endpoint := "/shipping/fetch_rates"
	if req.ServiceCode != "" {
		endpoint = "/shipping/fetch_rates/" + url.PathEscape(req.ServiceCode)
	}

	body, err := p.client.Post(ctx, endpoint, ratesReq)
	if err != nil {
		return nil, fmt.Errorf("fetch rates failed: %w", err)
	}

	var resp FetchRatesResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("rates parse failed: %w", err)
	}

	if resp.Status != "success" {
		return nil, fmt.Errorf("rates request failed: %s", resp.Message)
	}

	result := &shippingproviders.MultiRateResult{
		RequestToken: resp.Data.RequestToken,
	}

	for _, c := range resp.Data.Couriers {
		opt := courierToRateOption(c)
		result.Options = append(result.Options, opt)
	}

	if resp.Data.CheapestCourier != nil {
		opt := courierToRateOption(*resp.Data.CheapestCourier)
		result.Cheapest = &opt
	}

	if resp.Data.FastestCourier != nil {
		opt := courierToRateOption(*resp.Data.FastestCourier)
		result.Fastest = &opt
	}

	return result, nil
}

func (p *provider) CreateShipment(ctx context.Context, req CreateLabelInput) (*shippingproviders.ShipmentResult, error) {
	sbReq := CreateShipmentRequest{
		RequestToken: req.RequestToken,
		ServiceCode:  req.ServiceCode,
		CourierID:    req.CourierID,
	}

	body, err := p.client.Post(ctx, "/shipping/labels", sbReq)
	if err != nil {
		return nil, fmt.Errorf("create shipment failed: %w", err)
	}

	var resp CreateShipmentResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("create shipment parse failed: %w", err)
	}

	if resp.Status != "success" {
		return nil, fmt.Errorf("create shipment failed: %s", resp.Message)
	}

	return &shippingproviders.ShipmentResult{
		OrderID:        resp.Data.OrderID,
		TrackingNumber: resp.Data.Courier.TrackingCode,
		CarrierName:    resp.Data.Courier.Name,
		TrackingURL:    resp.Data.TrackingURL,
	}, nil
}

func (p *provider) TrackShipment(ctx context.Context, orderID string) (*shippingproviders.TrackingResult, error) {
	body, err := p.client.Get(ctx, "/shipping/labels/list/"+url.PathEscape(orderID))
	if err != nil {
		return nil, fmt.Errorf("get shipment failed: %w", err)
	}

	var resp GetShipmentsResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("shipment parse failed: %w", err)
	}

	if resp.Status != "success" || len(resp.Data.Results) == 0 {
		return nil, fmt.Errorf("shipment %s not found", orderID)
	}

	s := resp.Data.Results[0]
	var history []shippingproviders.TrackingEvent
	for _, e := range s.PackageStatus {
		history = append(history, shippingproviders.TrackingEvent{
			Status:    e.Status,
			Timestamp: e.Datetime,
		})
	}
	for _, e := range s.Events {
		history = append(history, shippingproviders.TrackingEvent{
			Status:      e.Message,
			Description: e.Location,
			Timestamp:   e.Captured,
		})
	}
	return &shippingproviders.TrackingResult{
		Status:      s.Status,
		TrackingURL: s.TrackingURL,
		History:     history,
	}, nil
}

func (p *provider) CancelShipment(ctx context.Context, orderID string) error {
	body, err := p.client.Post(ctx, "/shipping/labels/cancel/"+url.PathEscape(orderID), nil)
	if err != nil {
		return fmt.Errorf("cancel shipment failed: %w", err)
	}

	var resp CancelShipmentResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return fmt.Errorf("cancel shipment: failed to parse response: %w", err)
	}
	if resp.Status != "success" {
		return fmt.Errorf("cancel shipment: unexpected status %q: %s", resp.Status, resp.Message)
	}
	return nil
}

func (p *provider) GetCouriers(ctx context.Context) ([]shippingproviders.CourierInfo, error) {
	body, err := p.client.Get(ctx, "/shipping/couriers")
	if err != nil {
		return nil, fmt.Errorf("get couriers failed: %w", err)
	}

	var resp GetCouriersResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("couriers parse failed: %w", err)
	}

	couriers := make([]shippingproviders.CourierInfo, 0, len(resp.Data))
	for _, c := range resp.Data {
		couriers = append(couriers, shippingproviders.CourierInfo{
			Name:        c.Name,
			ServiceCode: c.ServiceCode,
			Image:       c.PinImage,
			Domestic:    c.Domestic,
			Status:      c.Status,
		})
	}

	return couriers, nil
}

var preferredCategories = []string{"fashion", "light weight"}

func (p *provider) getCategoryID(ctx context.Context) (int, error) {
	p.catOnce.Do(func() {
		body, err := p.client.Get(ctx, "/shipping/labels/categories")
		if err != nil {
			p.catErr = fmt.Errorf("fetch categories failed: %w", err)
			return
		}

		var resp GetCategoriesResponse
		if err := json.Unmarshal(body, &resp); err != nil {
			p.catErr = fmt.Errorf("categories parse failed: %w", err)
			return
		}

		if len(resp.Data) == 0 {
			p.catErr = fmt.Errorf("no package categories available")
			return
		}

		picked := resp.Data[0]
		for _, pref := range preferredCategories {
			for _, cat := range resp.Data {
				if strings.Contains(strings.ToLower(cat.Category), pref) {
					picked = cat
					goto done
				}
			}
		}
	done:
		p.catID = picked.CategoryID
		p.logger.Info("Shipbubble: using package category", "category_id", p.catID, "category", picked.Category)
	})
	return p.catID, p.catErr
}

func (p *provider) validateAddress(ctx context.Context, addr AddressInfo) (int, error) {
	h := sha256.Sum256([]byte(strings.ToLower(addr.Name + "|" + addr.Email + "|" + addr.Phone + "|" + addr.Address)))
	cacheKey := hex.EncodeToString(h[:])

	p.addrMu.Lock()
	if entry, ok := p.addrCache[cacheKey]; ok {
		if time.Now().Before(entry.expiry) {
			p.addrMu.Unlock()
			return entry.code, nil
		}
		delete(p.addrCache, cacheKey)
	}
	p.addrMu.Unlock()

	reqBody := ValidateAddressRequest{
		Name:    strings.TrimSpace(addr.Name),
		Email:   addr.Email,
		Phone:   addr.Phone,
		Address: addr.Address,
	}

	body, err := p.client.Post(ctx, "/shipping/address/validate", reqBody)
	if err != nil {
		return 0, fmt.Errorf("address validation failed: %w", err)
	}

	var resp ValidateAddressResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return 0, fmt.Errorf("address validation parse failed: %w", err)
	}

	if resp.Status != "success" {
		return 0, fmt.Errorf("address validation failed: %s", resp.Message)
	}

	code := resp.Data.AddressCode
	if code == 0 {
		return 0, fmt.Errorf("address validation returned no address code")
	}

	p.addrMu.Lock()
	if len(p.addrCache) >= addrCacheMaxSize {
		now := time.Now()
		for k, v := range p.addrCache {
			if now.After(v.expiry) {
				delete(p.addrCache, k)
			}
		}
		if len(p.addrCache) >= addrCacheMaxSize {
			i := 0
			for k := range p.addrCache {
				if i >= addrCacheMaxSize/2 {
					break
				}
				delete(p.addrCache, k)
				i++
			}
		}
	}
	p.addrCache[cacheKey] = addrCacheEntry{
		code:   code,
		expiry: time.Now().Add(addrCacheTTL),
	}
	p.addrMu.Unlock()

	p.logger.Info("Shipbubble: validated address", "name", addr.Name, "code", code)

	return code, nil
}

func courierToRateOption(c CourierOption) shippingproviders.RateOption {
	minDays, maxDays := estimateDeliveryDays(c.DeliveryETA)

	return shippingproviders.RateOption{
		CourierID:   c.CourierID,
		CourierName: c.CourierName,
		ServiceCode: c.ServiceCode,
		ServiceType: shippingproviders.ParseServiceType(c.ServiceType),
		CostNaira:   c.Total,
		MinDays:     minDays,
		MaxDays:     maxDays,
	}
}

func estimateDeliveryDays(eta string) (int, int) {
	if eta == "" {
		return 3, 7
	}

	t, err := time.Parse(time.RFC3339, eta)
	if err != nil {
		t, err = time.Parse("2006-01-02T15:04:05", eta)
		if err != nil {
			return shippingproviders.ParseETAString(eta)
		}
	}

	days := int(time.Until(t).Hours() / 24)
	if days < 1 {
		days = 1
	}

	minDays := days - 1
	if minDays < 1 {
		minDays = 1
	}

	return minDays, days
}

var _ shippingproviders.Provider = (*provider)(nil)