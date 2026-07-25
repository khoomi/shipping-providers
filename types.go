package shipproviders

type Name string

const (
	NameShipbubble Name = "shipbubble"
	NameFEZ        Name = "fez"
)

// Status represents a carrier shipment status value.
type Status string

const (
	StatusDispatched Status = "Dispatched"
	StatusInTransit  Status = "In Transit"
	StatusDelivered  Status = "Delivered"
	StatusCancelled  Status = "Cancelled"
	StatusReturned   Status = "Returned"
	StatusFailed     Status = "failed"
	StatusPickedUp   Status = "picked_up"
	StatusCompleted  Status = "completed"
	StatusLabelReady Status = "label_created"
)

// ServiceType is how a courier collects or delivers a shipment.
type ServiceType string

const (
	ServiceTypePickup  ServiceType = "pickup"
	ServiceTypeDropoff ServiceType = "dropoff"
)

// ParseServiceType normalizes a carrier API service type string.
func ParseServiceType(raw string) ServiceType {
	switch ServiceType(raw) {
	case ServiceTypePickup, ServiceTypeDropoff:
		return ServiceType(raw)
	default:
		return ServiceType(raw)
	}
}

func (s ServiceType) IsValid() bool {
	switch s {
	case ServiceTypePickup, ServiceTypeDropoff:
		return true
	default:
		return false
	}
}

// Kobo is the smallest currency unit (1 Naira = 100 kobo).
type Kobo int64

func KoboFromNaira(naira float64) Kobo {
	return Kobo(int64(roundNairaToKobo(naira)))
}

func (k Kobo) ToNaira() float64 {
	return float64(k) / 100
}

type RateResult struct {
	CostKobo Kobo
	MinDays  int
	MaxDays  int
}

type RateOption struct {
	CourierID          string
	CourierName        string
	ServiceCode        string
	ServiceType        ServiceType
	CostKobo           Kobo
	ShippingFeeSavings float64 // Naira; seller subsidy applied in core-api checkout
	MinDays            int
	MaxDays            int
}

type MultiRateResult struct {
	RequestToken string
	Options      []RateOption
	Cheapest     *RateOption
	Fastest      *RateOption
}

type ShipmentResult struct {
	OrderID        string
	TrackingNumber string
	CarrierName    string
	TrackingURL    string
}

type TrackingResult struct {
	Status      string
	TrackingURL string
	History     []TrackingEvent
}

type TrackingEvent struct {
	Status      string
	Description string
	Timestamp   string
}

type CourierInfo struct {
	Name        string
	ServiceCode string
	Image       string
	Domestic    bool
	Status      Status // "Operational" or "Not-operational"
}

func roundNairaToKobo(naira float64) int64 {
	// math.Round via strconv-free path for module independence in hot paths
	if naira >= 0 {
		return int64(naira*100 + 0.5)
	}
	return int64(naira*100 - 0.5)
}
