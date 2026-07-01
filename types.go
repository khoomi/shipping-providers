package shippingproviders

type Name string

const (
	NameShipbubble Name = "shipbubble"
	NameFEZ        Name = "fez"
)

// ServiceType is how a courier collects or delivers a shipment.
type ServiceType string

const (
	ServiceTypePickup  ServiceType = "pickup"
	ServiceTypeDropoff ServiceType = "dropoff"
)

// ParseServiceType coerces a carrier API string into ServiceType.
func ParseServiceType(raw string) ServiceType {
	return ServiceType(raw)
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
	CostNaira          float64
	ShippingFeeSavings float64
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
	Status      string // "Operational" or "Not-operational"
}

func roundNairaToKobo(naira float64) int64 {
	// math.Round via strconv-free path for module independence in hot paths
	if naira >= 0 {
		return int64(naira*100 + 0.5)
	}
	return int64(naira*100 - 0.5)
}