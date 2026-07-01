package shippingproviders

import "context"

// Provider is the minimal contract shared by all shipping providers.
type Provider interface {
	Name() Name
}

// ShipmentTracker is implemented by providers that support order tracking.
type ShipmentTracker interface {
	TrackShipment(ctx context.Context, orderID string) (*TrackingResult, error)
}

// ShipmentCanceller is implemented by providers that support shipment cancellation.
type ShipmentCanceller interface {
	CancelShipment(ctx context.Context, orderID string) error
}