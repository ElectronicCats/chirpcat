package gateway

import (
	"context"
	"testing"

	"github.com/electroniccats/chirpcat/internal/core"
)

func TestNewManager(t *testing.T) {
	m := NewManager()
	if m == nil {
		t.Fatal("expected manager, got nil")
	}

	if m.backends == nil {
		t.Error("expected backends map to be initialized")
	}
}

func TestManager_Register(t *testing.T) {
	m := NewManager()
	backend := &mockBackend{name: "test-backend"}

	m.Register(backend)

	if len(m.backends) != 1 {
		t.Errorf("expected 1 backend, got %d", len(m.backends))
	}

	if m.backends["test-backend"] == nil {
		t.Error("expected backend to be registered")
	}
}

func TestManager_Register_Multiple(t *testing.T) {
	m := NewManager()
	m.Register(&mockBackend{name: "backend-1"})
	m.Register(&mockBackend{name: "backend-2"})

	if len(m.backends) != 2 {
		t.Errorf("expected 2 backends, got %d", len(m.backends))
	}
}

// mockBackend for testing
type mockBackend struct {
	name string
}

func (m *mockBackend) Name() string {
	return m.name
}

func (m *mockBackend) Start(ctx context.Context, eventChan chan<- *core.PacketEvent) error {
	return nil
}

func (m *mockBackend) Stop(ctx context.Context) error {
	return nil
}

func (m *mockBackend) Status() BackendStatus {
	return BackendStatus{Name: m.name}
}
