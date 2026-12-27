// Package gateway provides the pluggable gateway adapter architecture.
// All gateway backends implement this interface to normalize packet observations.
package gateway

import (
	"errors"
	"context"
	"time"

	"github.com/electroniccats/chirpcat/internal/core"
)

// Backend defines the interface that all gateway adapters must implement.
// This abstraction allows ChirpCat to support multiple gateway types without
// changing the core logic.
type Backend interface {
	// Name returns the backend type identifier.
	Name() string

	// Start initializes the backend and begins packet reception.
	// The backend should send normalized PacketEvents on the provided channel.
	Start(ctx context.Context, eventChan chan<- *core.PacketEvent) error

	// Stop gracefully shuts down the backend.
	Stop(ctx context.Context) error

	// Status returns current backend status information.
	Status() BackendStatus
}

// BackendStatus contains runtime status information for a backend.
type BackendStatus struct {
	// Name is the backend identifier
	Name string `json:"name"`

	// Running indicates if the backend is active
	Running bool `json:"running"`

	// PacketsReceived is the total number of packets ingested
	PacketsReceived uint64 `json:"packets_received"`

	// PacketsDropped is the number of packets dropped due to errors
	PacketsDropped uint64 `json:"packets_dropped"`

	// StartTime is when the backend was started
	StartTime time.Time `json:"start_time"`

	// LastPacketTime is when the last packet was received
	LastPacketTime time.Time `json:"last_packet_time"`

	// ErrorMessage contains any error message if not backend is in error state
	ErrorMessage string `json:"error_message,omitempty"`

	// BackendSpecific contains backend-specific status fields
	BackendSpecific map[string]interface{} `json:"backend_specific,omitempty"`
}

// Manager manages multiple gateway backends.
type Manager struct {
	backends map[string]Backend
	status  map[string]BackendStatus
}

// NewManager creates a new gateway manager.
func NewManager() *Manager {
	return &Manager{
		backends: make(map[string]Backend),
		status:  make(map[string]BackendStatus),
	}
}

// Register adds a backend to the manager.
func (m *Manager) Register(backend Backend) {
	m.backends[backend.Name()] = backend
	m.status[backend.Name()] = BackendStatus{
		Name:            backend.Name(),
		Running:         false,
		PacketsReceived: 0,
		PacketsDropped: 0,
	}
}

// StartAll starts all registered backends.
func (m *Manager) StartAll(ctx context.Context, eventChan chan<- *core.PacketEvent) error {
	for name, backend := range m.backends {
		status := BackendStatus{
			Name:      backend.Name(),
			StartTime: time.Now(),
		}
		
		if err := backend.Start(ctx, eventChan); err != nil {
			status.ErrorMessage = err.Error()
			m.status[name] = status
			return err
		}
		status.Running = true
		m.status[name] = status
	}
	return nil
}

// StopAll stops all registered backends.
func (m *Manager) StopAll(ctx context.Context) error {
	for name, backend := range m.backends {
		status := m.status[name]
		if err := backend.Stop(ctx); err != nil {
			status.ErrorMessage = err.Error()
		}
		status.Running = false
		m.status[name] = status
	}
	return nil
}

// GetStatus returns status for all backends. Whether a backend runs, since
// when and with which start error is the manager's own record; the counters,
// the last packet time and the backend-specific fields (the radio's sweep
// position, for one) are read from the running backend at each call.
func (m *Manager) GetStatus() map[string]BackendStatus {
	out := make(map[string]BackendStatus, len(m.status))
	for name, status := range m.status {
		if backend, ok := m.backends[name]; ok && status.Running {
			live := backend.Status()
			status.PacketsReceived = live.PacketsReceived
			status.PacketsDropped = live.PacketsDropped
			status.LastPacketTime = live.LastPacketTime
			status.BackendSpecific = live.BackendSpecific
			if status.ErrorMessage == "" {
				status.ErrorMessage = live.ErrorMessage
			}
		}
		out[name] = status
	}
	return out
}

// SubBandController is implemented by a backend that can be told, while it
// runs, to stay on one US915 sub-band or to sweep again.
type SubBandController interface {
	// SetFixedSubBand keeps the radio on sub-band 1-8. 0 resumes the sweep.
	SetFixedSubBand(subBand int) error
}

// SetFixedSubBand passes the request to the running backend that can change
// sub-band. It fails when there is none.
func (m *Manager) SetFixedSubBand(subBand int) error {
	for name, backend := range m.backends {
		if !m.status[name].Running {
			continue
		}
		if c, ok := backend.(SubBandController); ok {
			return c.SetFixedSubBand(subBand)
		}
	}
	return errors.New("no running backend can change sub-band")
}
