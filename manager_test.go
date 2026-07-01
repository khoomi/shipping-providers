package shippingproviders

import "testing"

type mockProvider struct {
	name Name
}

func (m *mockProvider) Name() Name { return m.name }

func TestManager_RegisterAndHasProvider(t *testing.T) {
	m := NewManager()

	if m.HasProvider(NameShipbubble) {
		t.Fatal("expected no provider before registration")
	}

	m.Register(&mockProvider{name: NameShipbubble})

	if !m.HasProvider(NameShipbubble) {
		t.Fatal("expected provider after registration")
	}

	if m.HasProvider("gig") {
		t.Fatal("expected no provider for unregistered service")
	}
}

func TestManager_Get_Success(t *testing.T) {
	m := NewManager()
	mp := &mockProvider{name: NameShipbubble}
	m.Register(mp)

	got, err := m.Get(NameShipbubble)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != mp {
		t.Fatal("expected same provider instance")
	}
}

func TestManager_Get_NoProvider(t *testing.T) {
	m := NewManager()
	_, err := m.Get("gig")
	if err == nil {
		t.Fatal("expected error for unregistered provider")
	}
}

func TestManager_Get_NilManager(t *testing.T) {
	var m *Manager
	_, err := m.Get(NameShipbubble)
	if err == nil {
		t.Fatal("expected error for nil manager")
	}
}

func TestManager_RegisterNil(t *testing.T) {
	m := NewManager()
	m.Register(nil)
	if m.HasProvider(NameShipbubble) {
		t.Fatal("nil provider should not be registered")
	}
}

func TestManager_RegisterNilManager(t *testing.T) {
	var m *Manager
	m.Register(&mockProvider{name: NameShipbubble})
}