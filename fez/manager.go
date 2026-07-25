package fez

import (
	"fmt"

	shipproviders "github.com/khoomi/shipproviders"
)

// FromManager returns the typed FEZ provider from a manager registry.
func FromManager(mgr *shipproviders.Manager) (Provider, error) {
	if mgr == nil {
		return nil, fmt.Errorf("shipping manager is not configured")
	}
	p, err := mgr.Get(shipproviders.NameFEZ)
	if err != nil {
		return nil, err
	}
	fp, ok := p.(Provider)
	if !ok || fp == nil {
		return nil, fmt.Errorf("registered provider %q does not implement fez.Provider", shipproviders.NameFEZ)
	}
	return fp, nil
}
