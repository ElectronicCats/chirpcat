// Package semtechhal provides direct SX1302/SX1303 concentrator access via libloragw.
// Build with -tags semtechhal to enable cgo bindings (requires libloragw installed).
package semtechhal

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/electroniccats/chirpcat/internal/config"
	"github.com/electroniccats/chirpcat/internal/core"
	"github.com/electroniccats/chirpcat/internal/gateway"
)

// Backend implements direct concentrator access via Semtech HAL.
type Backend struct {
	cfg             config.SemtechHALConfig
	running         bool
	spiDevice       string
	resetPin        int
	packetsReceived uint64
	packetsDropped  uint64
	startTime       time.Time
	lastPacketTime  time.Time
	mu              sync.RWMutex
	cancel          context.CancelFunc
	wg              sync.WaitGroup
}

// New creates a new Semtech HAL backend.
func New(cfg config.SemtechHALConfig) *Backend {
	return &Backend{
		cfg:       cfg,
		spiDevice: cfg.SPIDevice,
		resetPin:  cfg.ResetPin,
	}
}

// Name returns the backend identifier.
func (b *Backend) Name() string {
	return "semtech-hal"
}

// Start returns an error - requires libloragw.
func (b *Backend) Start(ctx context.Context, eventChan chan<- *core.PacketEvent) error {
	return fmt.Errorf("semtech-hal backend requires libloragw - build with -tags semtechhal and ensure libloragw is installed from https://github.com/Lora-net/sx1302_hal")
}

// Stop gracefully shuts down the backend.
func (b *Backend) Stop(ctx context.Context) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.running = false
	return nil
}

// Status returns current backend status.
func (b *Backend) Status() gateway.BackendStatus {
	b.mu.RLock()
	defer b.mu.RUnlock()

	return gateway.BackendStatus{
		Name:            b.Name(),
		Running:         b.running,
		PacketsReceived: b.packetsReceived,
		PacketsDropped:  b.packetsDropped,
		StartTime:       b.startTime,
		LastPacketTime:  b.lastPacketTime,
		BackendSpecific: map[string]interface{}{
			"spi_device": b.spiDevice,
			"reset_pin":  b.resetPin,
			"note":       "requires -tags semtechhal and libloragw",
		},
	}
}
