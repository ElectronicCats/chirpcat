package dispatch

import (
	"testing"

	"github.com/electroniccats/chirpcat/internal/config"
)

func TestNewDispatcher(t *testing.T) {
	cfg := &config.DispatcherConfig{
		Enabled:                true,
		HeartbeatTimeoutSeconds: 60,
		MaxRetries:             3,
		TransmitEnabled:        false,
	}

	d := NewDispatcher(cfg, nil)
	if d == nil {
		t.Fatal("expected dispatcher, got nil")
	}
}

func TestDispatcher_Events(t *testing.T) {
	cfg := &config.DispatcherConfig{
		Enabled:                true,
		HeartbeatTimeoutSeconds: 60,
	}

	d := NewDispatcher(cfg, nil)
	events := d.Events()

	if events == nil {
		t.Error("expected events channel, got nil")
	}
}

func TestDispatcher_TransmitDisabled(t *testing.T) {
	cfg := &config.DispatcherConfig{
		Enabled:         true,
		TransmitEnabled: false,
	}

	d := NewDispatcher(cfg, nil)
	if d.cfg.TransmitEnabled {
		t.Error("transmit should be disabled")
	}
}
