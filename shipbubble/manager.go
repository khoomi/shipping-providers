package shipbubble

import (
	"fmt"

	shippingproviders "github.com/khoomi/shipping-providers"
)

// FromManager returns the typed Shipbubble provider from a manager registry.
func FromManager(mgr *shippingproviders.Manager) (Provider, error) {
	if mgr == nil {
		return nil, fmt.Errorf("shipping manager is not configured")
	}
	p, err := mgr.Get(shippingproviders.NameShipbubble)
	if err != nil {
		return nil, err
	}
	return AsProvider(p)
}