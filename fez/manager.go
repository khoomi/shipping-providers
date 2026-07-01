package fez

import (
	"fmt"

	shippingproviders "github.com/khoomi/shipping-providers"
)

// FromManager returns the typed FEZ provider from a manager registry.
func FromManager(mgr *shippingproviders.Manager) (Provider, error) {
	if mgr == nil {
		return nil, fmt.Errorf("shipping manager is not configured")
	}
	p, err := mgr.Get(shippingproviders.NameFEZ)
	if err != nil {
		return nil, err
	}
	fp, ok := p.(Provider)
	if !ok || fp == nil {
		return nil, fmt.Errorf("registered provider %q does not implement fez.Provider", shippingproviders.NameFEZ)
	}
	return fp, nil
}