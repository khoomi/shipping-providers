package shippingproviders

import "fmt"

type Manager struct {
	providers map[Name]Provider
}

func NewManager() *Manager {
	return &Manager{
		providers: make(map[Name]Provider),
	}
}

func (m *Manager) Register(p Provider) {
	if m == nil || p == nil {
		return
	}
	m.providers[p.Name()] = p
}

func (m *Manager) Get(name Name) (Provider, error) {
	if m == nil {
		return nil, fmt.Errorf("shipping manager is not configured")
	}
	p, ok := m.providers[name]
	if !ok || p == nil {
		return nil, fmt.Errorf("shipping provider %q is not available", name)
	}
	return p, nil
}

func (m *Manager) HasProvider(name Name) bool {
	if m == nil {
		return false
	}
	_, ok := m.providers[name]
	return ok
}