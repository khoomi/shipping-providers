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
	sb, ok := p.(Provider)
	if !ok || sb == nil {
		return nil, fmt.Errorf("registered provider %q does not implement shipbubble.Provider", shippingproviders.NameShipbubble)
	}
	return sb, nil
}