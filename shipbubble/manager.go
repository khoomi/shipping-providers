package shipbubble

import (
	"fmt"

	shipproviders "github.com/khoomi/shipproviders"
)

// FromManager returns the typed Shipbubble provider from a manager registry.
func FromManager(mgr *shipproviders.Manager) (Provider, error) {
	if mgr == nil {
		return nil, fmt.Errorf("shipping manager is not configured")
	}
	p, err := mgr.Get(shipproviders.NameShipbubble)
	if err != nil {
		return nil, err
	}
	sb, ok := p.(Provider)
	if !ok || sb == nil {
		return nil, fmt.Errorf("registered provider %q does not implement shipbubble.Provider", shipproviders.NameShipbubble)
	}
	return sb, nil
}
