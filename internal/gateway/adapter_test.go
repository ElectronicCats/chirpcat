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

// liveBackend reports a status that changes while it runs, like the radio
// backend's sweep position and packet counter.
type liveBackend struct {
	packets uint64
	subBand int
}

func (b *liveBackend) Name() string { return "live" }
func (b *liveBackend) Start(ctx context.Context, eventChan chan<- *core.PacketEvent) error {
	return nil
}
func (b *liveBackend) Stop(ctx context.Context) error { return nil }
func (b *liveBackend) Status() BackendStatus {
	return BackendStatus{
		Name:            "live",
		PacketsReceived: b.packets,
		BackendSpecific: map[string]interface{}{"current_subband": b.subBand},
	}
}

func TestManager_GetStatusReportsTheLiveStateOfARunningBackend(t *testing.T) {
	m := NewManager()
	b := &liveBackend{}
	m.Register(b)
	if err := m.StartAll(context.Background(), make(chan *core.PacketEvent)); err != nil {
		t.Fatal(err)
	}

	b.packets, b.subBand = 7, 3
	st := m.GetStatus()["live"]
	if !st.Running || st.StartTime.IsZero() {
		t.Errorf("running = %v, start time = %v, want the manager's own record kept", st.Running, st.StartTime)
	}
	if st.PacketsReceived != 7 {
		t.Errorf("packets received = %d, want 7", st.PacketsReceived)
	}
	if got := st.BackendSpecific["current_subband"]; got != 3 {
		t.Errorf("current_subband = %v, want 3", got)
	}

	b.subBand = 4
	if got := m.GetStatus()["live"].BackendSpecific["current_subband"]; got != 4 {
		t.Errorf("after the backend moved on: current_subband = %v, want 4", got)
	}

	if err := m.StopAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if m.GetStatus()["live"].Running {
		t.Error("stopped backend is reported as running")
	}
}

// tunableBackend records the sub-band it is told to stay on.
type tunableBackend struct {
	mockBackend
	fixed int
}

func (b *tunableBackend) SetFixedSubBand(subBand int) error {
	b.fixed = subBand
	return nil
}

func TestManager_SetFixedSubBandReachesARunningBackendThatSupportsIt(t *testing.T) {
	m := NewManager()
	plain := &mockBackend{name: "plain"}
	radio := &tunableBackend{mockBackend: mockBackend{name: "radio"}, fixed: -1}
	m.Register(plain)
	m.Register(radio)
	if err := m.StartAll(context.Background(), make(chan *core.PacketEvent, 1)); err != nil {
		t.Fatal(err)
	}

	if err := m.SetFixedSubBand(8); err != nil {
		t.Fatalf("SetFixedSubBand(8) = %v, want nil", err)
	}
	if radio.fixed != 8 {
		t.Errorf("backend was told sub-band %d, want 8", radio.fixed)
	}
}

func TestManager_SetFixedSubBandFailsWhenNoBackendSupportsIt(t *testing.T) {
	m := NewManager()
	m.Register(&mockBackend{name: "plain"})
	if err := m.StartAll(context.Background(), make(chan *core.PacketEvent, 1)); err != nil {
		t.Fatal(err)
	}

	if err := m.SetFixedSubBand(8); err == nil {
		t.Error("SetFixedSubBand(8) = nil, want an error when no backend can do it")
	}
}
