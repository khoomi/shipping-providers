package shipbubble

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	shippingproviders "github.com/khoomi/shipping-providers"
)

// --- estimateDeliveryDays ---

func TestEstimateDeliveryDays_Empty(t *testing.T) {
	min, max := estimateDeliveryDays("")
	if min != 3 || max != 7 {
		t.Fatalf("expected (3,7), got (%d,%d)", min, max)
	}
}

func TestEstimateDeliveryDays_InvalidFormat(t *testing.T) {
	min, max := estimateDeliveryDays("not-a-date")
	if min != 3 || max != 7 {
		t.Fatalf("expected (3,7), got (%d,%d)", min, max)
	}
}

func TestEstimateDeliveryDays_RFC3339(t *testing.T) {
	eta := time.Now().Add(5 * 24 * time.Hour).Format(time.RFC3339)
	min, max := estimateDeliveryDays(eta)
	if max < 4 || max > 6 {
		t.Fatalf("expected max ~5, got %d", max)
	}
	if min < 3 || min > 5 {
		t.Fatalf("expected min ~4, got %d", min)
	}
}

func TestEstimateDeliveryDays_ISO8601NoTZ(t *testing.T) {
	eta := time.Now().Add(3 * 24 * time.Hour).Format("2006-01-02T15:04:05")
	_, max := estimateDeliveryDays(eta)
	if max < 2 || max > 4 {
		t.Fatalf("expected max ~3, got %d", max)
	}
}

func TestEstimateDeliveryDays_PastDate(t *testing.T) {
	eta := time.Now().Add(-48 * time.Hour).Format(time.RFC3339)
	min, max := estimateDeliveryDays(eta)
	if min != 1 || max != 1 {
		t.Fatalf("expected (1,1) for past date, got (%d,%d)", min, max)
	}
}

// --- courierToRateOption ---

func TestCourierToRateOption(t *testing.T) {
	eta := time.Now().Add(4 * 24 * time.Hour).Format(time.RFC3339)
	c := CourierOption{
		CourierID:   "abc-123",
		CourierName: "DHL",
		ServiceCode: "dhl_express",
		ServiceType: "pickup",
		Total:       2500.50,
		DeliveryETA: eta,
	}

	opt := courierToRateOption(c)

	if opt.CourierID != "abc-123" {
		t.Fatalf("expected abc-123, got %s", opt.CourierID)
	}
	if opt.CourierName != "DHL" {
		t.Fatalf("expected DHL, got %s", opt.CourierName)
	}
	if opt.ServiceCode != "dhl_express" {
		t.Fatalf("expected dhl_express, got %s", opt.ServiceCode)
	}
	if opt.ServiceType != shippingproviders.ServiceTypePickup {
		t.Fatalf("expected pickup, got %s", opt.ServiceType)
	}
	if opt.CostNaira != 2500.50 {
		t.Fatalf("expected 2500.50, got %f", opt.CostNaira)
	}
	if opt.MinDays < 1 || opt.MaxDays < 1 {
		t.Fatalf("expected positive days, got min=%d max=%d", opt.MinDays, opt.MaxDays)
	}
}

// --- Address cache ---

func TestValidateAddress_CacheHit(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		resp := ValidateAddressResponse{
			Status: "success",
			Data:   ValidatedAddressData{AddressCode: 42},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	p := newTestProvider(srv.URL)

	addr := AddressInfo{
		Name:    "John Doe",
		Email:   "john@example.com",
		Phone:   "08012345678",
		Address: "123 Test St, Lagos",
	}

	code, err := p.validateAddress(context.Background(), addr)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if code != 42 {
		t.Fatalf("expected 42, got %d", code)
	}
	if calls != 1 {
		t.Fatalf("expected 1 API call, got %d", calls)
	}

	code, err = p.validateAddress(context.Background(), addr)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if code != 42 {
		t.Fatalf("expected 42, got %d", code)
	}
	if calls != 1 {
		t.Fatalf("expected still 1 API call (cache hit), got %d", calls)
	}
}

func TestValidateAddress_CacheExpiry(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		resp := ValidateAddressResponse{
			Status: "success",
			Data:   ValidatedAddressData{AddressCode: 42},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	p := newTestProvider(srv.URL)

	addr := AddressInfo{
		Name:    "Jane",
		Email:   "jane@example.com",
		Phone:   "08099999999",
		Address: "456 Test Ave",
	}

	_, _ = p.validateAddress(context.Background(), addr)
	if calls != 1 {
		t.Fatalf("expected 1 call, got %d", calls)
	}

	p.addrMu.Lock()
	for k, v := range p.addrCache {
		v.expiry = time.Now().Add(-time.Second)
		p.addrCache[k] = v
	}
	p.addrMu.Unlock()

	_, _ = p.validateAddress(context.Background(), addr)
	if calls != 2 {
		t.Fatalf("expected 2 calls after expiry, got %d", calls)
	}
}

func TestValidateAddress_CacheEviction(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := ValidateAddressResponse{
			Status: "success",
			Data:   ValidatedAddressData{AddressCode: 1},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	p := newTestProvider(srv.URL)

	for i := 0; i < addrCacheMaxSize; i++ {
		p.addrCache[string(rune(i))] = addrCacheEntry{
			code:   i,
			expiry: time.Now().Add(time.Hour),
		}
	}

	addr := AddressInfo{
		Name:    "Evict Test",
		Email:   "evict@example.com",
		Phone:   "08000000000",
		Address: "999 New Address",
	}
	_, err := p.validateAddress(context.Background(), addr)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	p.addrMu.Lock()
	size := len(p.addrCache)
	p.addrMu.Unlock()
	if size >= addrCacheMaxSize {
		t.Fatalf("expected cache size < %d after eviction, got %d", addrCacheMaxSize, size)
	}
}

func TestValidateAddress_APIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"status":"error","message":"server error"}`))
	}))
	defer srv.Close()

	p := newTestProvider(srv.URL)

	_, err := p.validateAddress(context.Background(), AddressInfo{
		Name:    "Error Test",
		Phone:   "08011111111",
		Address: "Fail Street",
	})
	if err == nil {
		t.Fatal("expected error from API failure")
	}
}

func TestValidateAddress_ZeroAddressCode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := ValidateAddressResponse{
			Status: "success",
			Data:   ValidatedAddressData{AddressCode: 0},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	p := newTestProvider(srv.URL)

	_, err := p.validateAddress(context.Background(), AddressInfo{
		Name:    "Zero Code",
		Phone:   "08022222222",
		Address: "Zero Street",
	})
	if err == nil {
		t.Fatal("expected error for zero address code")
	}
}

// --- GetRate ---

func TestGetRate_ReturnsError_NoRates(t *testing.T) {
	srv := newMockShipbubbleServer(t, mockResponses{
		validateAddress: &ValidateAddressResponse{
			Status: "success",
			Data:   ValidatedAddressData{AddressCode: 1},
		},
		fetchRates: &FetchRatesResponse{
			Status: "success",
			Data:   FetchRatesData{RequestToken: "tok"},
		},
	})
	defer srv.Close()

	p := newTestProvider(srv.URL)
	_, err := p.GetRate(context.Background(), RatesInput{
		Sender:    AddressInfo{Name: "Sender", Phone: "080", Address: "Addr"},
		Recipient: AddressInfo{Name: "Recv", Phone: "081", Address: "Addr2"},
		WeightKG:  1,
	})
	if err == nil {
		t.Fatal("expected error when no rates available")
	}
}

func TestGetRate_ReturnsCheapest(t *testing.T) {
	cheapest := CourierOption{
		CourierID:   "cheap",
		CourierName: "Budget",
		Total:       1500,
		DeliveryETA: time.Now().Add(5 * 24 * time.Hour).Format(time.RFC3339),
	}
	srv := newMockShipbubbleServer(t, mockResponses{
		validateAddress: &ValidateAddressResponse{
			Status: "success",
			Data:   ValidatedAddressData{AddressCode: 1},
		},
		fetchRates: &FetchRatesResponse{
			Status: "success",
			Data: FetchRatesData{
				RequestToken:    "tok",
				CheapestCourier: &cheapest,
				Couriers:        []CourierOption{cheapest},
			},
		},
	})
	defer srv.Close()

	p := newTestProvider(srv.URL)
	result, err := p.GetRate(context.Background(), RatesInput{
		Sender:    AddressInfo{Name: "Sender", Phone: "080", Address: "Addr"},
		Recipient: AddressInfo{Name: "Recv", Phone: "081", Address: "Addr2"},
		WeightKG:  1,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.CostKobo != 150000 {
		t.Fatalf("expected 150000 kobo, got %d", result.CostKobo)
	}
}

// --- FetchRates response parsing ---

func TestFetchRates_ParsesCouriers(t *testing.T) {
	fastest := CourierOption{
		CourierID:   "fast",
		CourierName: "Express",
		Total:       5000,
		DeliveryETA: time.Now().Add(2 * 24 * time.Hour).Format(time.RFC3339),
	}
	cheapest := CourierOption{
		CourierID:   "cheap",
		CourierName: "Economy",
		Total:       1000,
		DeliveryETA: time.Now().Add(7 * 24 * time.Hour).Format(time.RFC3339),
	}
	srv := newMockShipbubbleServer(t, mockResponses{
		validateAddress: &ValidateAddressResponse{
			Status: "success",
			Data:   ValidatedAddressData{AddressCode: 10},
		},
		fetchRates: &FetchRatesResponse{
			Status: "success",
			Data: FetchRatesData{
				RequestToken:    "tok-123",
				Couriers:        []CourierOption{fastest, cheapest},
				FastestCourier:  &fastest,
				CheapestCourier: &cheapest,
			},
		},
	})
	defer srv.Close()

	p := newTestProvider(srv.URL)
	result, err := p.FetchRates(context.Background(), RatesInput{
		Sender:    AddressInfo{Name: "S", Phone: "080", Address: "A"},
		Recipient: AddressInfo{Name: "R", Phone: "081", Address: "B"},
		WeightKG:  2,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.RequestToken != "tok-123" {
		t.Fatalf("expected tok-123, got %s", result.RequestToken)
	}
	if len(result.Options) != 2 {
		t.Fatalf("expected 2 options, got %d", len(result.Options))
	}
	if result.Cheapest == nil || result.Cheapest.CourierName != "Economy" {
		t.Fatal("expected cheapest to be Economy")
	}
	if result.Fastest == nil || result.Fastest.CourierName != "Express" {
		t.Fatal("expected fastest to be Express")
	}
}

// --- AsProvider ---

func TestAsProvider_Success(t *testing.T) {
	p := New(Config{APIKey: "test"})
	got, err := AsProvider(p)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != p {
		t.Fatal("expected same provider instance")
	}
}

type fakeProvider struct{}

func (fakeProvider) Name() shippingproviders.Name { return "fake" }

func TestAsProvider_WrongType(t *testing.T) {
	_, err := AsProvider(fakeProvider{})
	if err == nil {
		t.Fatal("expected error for wrong provider type")
	}
}

// --- Test helpers ---

type mockResponses struct {
	validateAddress *ValidateAddressResponse
	fetchRates      *FetchRatesResponse
}

func newMockShipbubbleServer(t *testing.T, mocks mockResponses) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/shipping/address/validate":
			if mocks.validateAddress != nil {
				_ = json.NewEncoder(w).Encode(mocks.validateAddress)
			} else {
				w.WriteHeader(http.StatusInternalServerError)
			}
		case r.URL.Path == "/shipping/labels/categories":
			_ = json.NewEncoder(w).Encode(GetCategoriesResponse{
				Status: "success",
				Data: []CategoryListItem{
					{CategoryID: 1, Category: "fashion"},
				},
			})
		case len(r.URL.Path) >= len("/shipping/fetch_rates"):
			if mocks.fetchRates != nil {
				_ = json.NewEncoder(w).Encode(mocks.fetchRates)
			} else {
				w.WriteHeader(http.StatusInternalServerError)
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

func newTestProvider(baseURL string) *provider {
	return &provider{
		client: newAPIClient("test-key", http.DefaultClient, baseURL),
		logger: slog.Default(),
		addrCache: make(map[string]addrCacheEntry),
	}
}