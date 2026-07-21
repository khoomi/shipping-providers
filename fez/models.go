package fez

import "encoding/json"

const defaultBaseURL = "https://api.fezdelivery.co/v1"

// RateInput is the typed input for FEZ rate lookups.
type RateInput struct {
	OriginState, DestState string
	WeightKG               int
}

// CreateOrderInput is the typed input for creating a FEZ shipment.
type CreateOrderInput struct {
	RecipientName, RecipientPhone, RecipientEmail string
	RecipientAddress, RecipientState                string
	PickUpState, PickUpAddress                      string
	SenderName, SenderPhone, SenderAddress           string
	ThirdParty                                      bool
	ItemDescription, ValueOfItem                    string
	Weight                                          int
	UniqueID, BatchID                               string
}

// Auth

type AuthRequest struct {
	UserID   string `json:"user_id"`
	Password string `json:"password"`
}

type AuthResponse struct {
	Status      string `json:"status"`
	AuthDetails struct {
		AuthToken   string `json:"authToken"`
		ExpireToken string `json:"expireToken"`
	} `json:"authDetails"`
	OrgDetails struct {
		SecretKey string `json:"secret-key"`
	} `json:"orgDetails"`
}

// Cost

type CostRequest struct {
	State       string `json:"state"`
	PickUpState string `json:"pickUpState,omitempty"`
	Weight      int    `json:"weight,omitempty"`
}

type CostResponse struct {
	Status      string          `json:"status"`
	Description string          `json:"description"`
	Cost        json.RawMessage `json:"cost"` // can be object or array
	VAT         struct {
		VATAmount  float64 `json:"vatAmount"`
		VATPercent float64 `json:"vatPercent"`
	} `json:"vat"`
	TotalCost float64 `json:"totalCost"`
}

// Delivery Time

type DeliveryTimeRequest struct {
	DeliveryType string `json:"delivery_type"`
	PickUpState  string `json:"pick_up_state,omitempty"`
	DropOffState string `json:"drop_off_state,omitempty"`
}

type DeliveryTimeResponse struct {
	Status string `json:"status"`
	Data   struct {
		ETA string `json:"eta"`
	} `json:"data"`
}

// Create Order - sent as array

type CreateOrderItem struct {
	RecipientName    string `json:"recipientName"`
	RecipientPhone   string `json:"recipientPhone"`
	RecipientEmail   string `json:"recipientEmail,omitempty"`
	RecipientAddress string `json:"recipientAddress"`
	RecipientState   string `json:"recipientState"`
	PickUpState      string `json:"pickUpState,omitempty"`
	PickUpAddress    string `json:"pickUpAddress,omitempty"`
	ThirdParty       string `json:"thirdparty,omitempty"`
	SenderName       string `json:"senderName,omitempty"`
	SenderAddress    string `json:"senderAddress,omitempty"`
	SenderPhone      string `json:"senderPhone,omitempty"`
	ItemDescription  string `json:"itemDescription,omitempty"`
	ValueOfItem      string `json:"valueOfItem"`
	Weight           int    `json:"weight"`
	UniqueID         string `json:"uniqueID"`
	BatchID          string `json:"BatchID"`
}

type CreateOrderResponse struct {
	Status      string            `json:"status"`
	Description string            `json:"description"`
	OrderNos    map[string]string `json:"orderNos"`
}

// Track

type TrackResponse struct {
	Status string `json:"status"`
	Order  struct {
		OrderNo     string `json:"orderNo"`
		OrderStatus string `json:"orderStatus"`
	} `json:"order"`
	History []TrackHistoryEntry `json:"history"`
}

type TrackHistoryEntry struct {
	OrderStatus        string `json:"orderStatus"`
	StatusDescription  string `json:"statusDescription"`
	StatusCreationDate string `json:"statusCreationDate"`
}

// Delete

type DeleteOrderRequest struct {
	OrderNo string `json:"orderNo"`
}

// Webhook

type WebhookPayload struct {
	OrderNumber string `json:"orderNumber"`
	Status      string `json:"status"`
}