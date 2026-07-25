package shipbubble

import "encoding/json"

// --- Address Validation ---

type ValidateAddressRequest struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Phone   string `json:"phone"`
	Address string `json:"address"`
}

type ValidateAddressResponse struct {
	Status  string               `json:"status"`
	Message string               `json:"message"`
	Data    ValidatedAddressData `json:"data"`
}

type ValidatedAddressData struct {
	AddressCode      int     `json:"address_code"`
	Name             string  `json:"name"`
	Email            string  `json:"email"`
	Phone            string  `json:"phone"`
	Address          string  `json:"address"`
	FormattedAddress string  `json:"formatted_address"`
	Country          string  `json:"country"`
	CountryCode      string  `json:"country_code"`
	City             string  `json:"city"`
	CityCode         string  `json:"city_code"`
	State            string  `json:"state"`
	StateCode        string  `json:"state_code"`
	PostalCode       string  `json:"postal_code"`
	Latitude         float64 `json:"latitude"`
	Longitude        float64 `json:"longitude"`
}

// --- Fetch Rates ---

type PackageItem struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	UnitWeight  string `json:"unit_weight"` // in KG (string per Shipbubble API)
	UnitAmount  string `json:"unit_amount"` // in Naira (string per Shipbubble API)
	Quantity    string `json:"quantity"`
}

type PackageDimension struct {
	Length float64 `json:"length"` // in CM
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

type FetchRatesRequest struct {
	SenderAddressCode    int              `json:"sender_address_code"`
	ReceiverAddressCode  int              `json:"reciever_address_code"` // Shipbubble uses this spelling
	PickupDate           string           `json:"pickup_date"`           // yyyy-mm-dd
	CategoryID           int              `json:"category_id"`
	PackageItems         []PackageItem    `json:"package_items"`
	PackageDimension     PackageDimension `json:"package_dimension"`
	ServiceType          string           `json:"service_type,omitempty"`
	DeliveryInstructions string           `json:"delivery_instructions,omitempty"`
}

type FetchRatesResponse struct {
	Status  string         `json:"status"`
	Message string         `json:"message"`
	Data    FetchRatesData `json:"data"`
}

type FetchRatesData struct {
	RequestToken    string          `json:"request_token"`
	Couriers        []CourierOption `json:"couriers"`
	FastestCourier  *CourierOption  `json:"fastest_courier"`
	CheapestCourier *CourierOption  `json:"cheapest_courier"`
	CheckoutData    *CheckoutData   `json:"checkout_data"`
}

type CourierOption struct {
	CourierID      string          `json:"courier_id"`
	CourierName    string          `json:"courier_name"`
	CourierImage   string          `json:"courier_image"`
	ServiceCode    string          `json:"service_code"`
	ServiceType    string          `json:"service_type"` // "pickup" or "dropoff"
	Currency       string          `json:"currency"`
	RateCardAmount float64         `json:"rate_card_amount"`
	Total          float64         `json:"total"`
	VAT            float64         `json:"vat"`
	Discount       json.RawMessage `json:"discount"` // can be number or object
	PickupETA      string          `json:"pickup_eta_time"`
	DeliveryETA    string          `json:"delivery_eta_time"`
	IsCODAvailable bool            `json:"is_cod_available"`
	TrackingLevel  int             `json:"tracking_level"`
}

type CheckoutData struct {
	ShipFrom      CheckoutAddress `json:"ship_from"`
	ShipTo        CheckoutAddress `json:"ship_to"`
	Currency      string          `json:"currency"`
	PackageAmount float64         `json:"package_amount"`
	PackageWeight float64         `json:"package_weight"`
	PickupDate    string          `json:"pickup_date"`
}

type CheckoutAddress struct {
	Name    string `json:"name"`
	Phone   string `json:"phone"`
	Email   string `json:"email"`
	Address string `json:"address"`
}

// --- Create Shipment ---

type CreateShipmentRequest struct {
	RequestToken string `json:"request_token"`
	ServiceCode  string `json:"service_code"`
	CourierID    string `json:"courier_id"`
}

type CreateShipmentResponse struct {
	Status  string             `json:"status"`
	Message string             `json:"message"`
	Data    CreateShipmentData `json:"data"`
}

type CreateShipmentData struct {
	OrderID     string          `json:"order_id"`
	Courier     ShipmentCourier `json:"courier"`
	Status      string          `json:"status"`
	ShipFrom    CheckoutAddress `json:"ship_from"`
	ShipTo      CheckoutAddress `json:"ship_to"`
	Payment     PaymentInfo     `json:"payment"`
	TrackingURL string          `json:"tracking_url"`
	Date        string          `json:"date"`
}

type ShipmentCourier struct {
	Name            string `json:"name"`
	Email           string `json:"email"`
	Phone           string `json:"phone"`
	TrackingCode    string `json:"tracking_code"`
	TrackingMessage string `json:"tracking_message"`
	RiderInfo       string `json:"rider_info"`
}

type PaymentInfo struct {
	ShippingFee float64 `json:"shipping_fee"`
	Type        string  `json:"type"`
	Status      string  `json:"status"`
	Currency    string  `json:"currency"`
}

// --- Cancel Shipment ---

type CancelShipmentResponse struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}

// --- Tracking ---

type GetShipmentsResponse struct {
	Status  string        `json:"status"`
	Message string        `json:"message"`
	Data    ShipmentsData `json:"data"`
}

type ShipmentsData struct {
	Results []ShipmentData `json:"results"`
}

type ShipmentData struct {
	OrderID        string          `json:"order_id"`
	Status         string          `json:"status"`
	Courier        ShipmentCourier `json:"courier"`
	ShipFrom       CheckoutAddress `json:"ship_from"`
	ShipTo         CheckoutAddress `json:"ship_to"`
	PackageStatus  []PackageStatus `json:"package_status"`
	DropoffStation interface{}     `json:"dropoff_station"`
	PickupStation  interface{}     `json:"pickup_station"`
	WaybillDoc     interface{}     `json:"waybill_document"`
	Events         []ShipmentEvent `json:"events"`
	TrackingURL    string          `json:"tracking_url"`
	Date           string          `json:"date"`
}

type PackageStatus struct {
	Status   string `json:"status"`
	Datetime string `json:"datetime"`
}

type ShipmentEvent struct {
	Location string `json:"location"`
	Message  string `json:"message"`
	Captured string `json:"captured"`
}

// --- Couriers ---

type GetCouriersResponse struct {
	Status  string        `json:"status"`
	Message string        `json:"message"`
	Data    []CourierData `json:"data"`
}

type CourierData struct {
	Name              string            `json:"name"`
	ServiceCode       string            `json:"service_code"`
	PinImage          string            `json:"pin_image"`
	OriginCountry     string            `json:"origin_country"`
	Domestic          bool              `json:"domestic"`
	International     bool              `json:"international"`
	Express           bool              `json:"express"`
	Status            string            `json:"status"` // "operational" or "not-operational"
	PackageCategories []PackageCategory `json:"package_categories"`
}

type PackageCategory struct {
	ID       string `json:"id"`
	Category string `json:"category"`
}

// --- Package Categories ---

type GetCategoriesResponse struct {
	Status  string             `json:"status"`
	Message string             `json:"message"`
	Data    []CategoryListItem `json:"data"`
}

type CategoryListItem struct {
	CategoryID int    `json:"category_id"`
	Category   string `json:"category"`
}

// --- Webhooks ---
// Webhook payloads are FLAT (not nested under "data").
// See https://docs.shipbubble.com/api-reference/webhooks

type WebhookPayload struct {
	Event          string          `json:"event"`
	OrderID        string          `json:"order_id"`
	Status         string          `json:"status"`
	Courier        ShipmentCourier `json:"courier"`
	ShipFrom       CheckoutAddress `json:"ship_from"`
	ShipTo         CheckoutAddress `json:"ship_to"`
	ToBeProcessed  string          `json:"to_be_processed"`
	Payment        PaymentInfo     `json:"payment"`
	PackageStatus  []PackageStatus `json:"package_status"`
	Insurance      interface{}     `json:"insurance"`
	Events         []ShipmentEvent `json:"events"`
	DropoffStation interface{}     `json:"dropoff_station"`
	PickupStation  interface{}     `json:"pickup_station"`
	TrackingURL    string          `json:"tracking_url"`
	WaybillDoc     interface{}     `json:"waybill_document"`
	Date           string          `json:"date"`
}
