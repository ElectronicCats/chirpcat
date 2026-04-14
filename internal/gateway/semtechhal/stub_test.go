//go:build !semtechhal

package semtechhal

import (
	"context"
	"testing"

	"github.com/electroniccats/chirpcat/internal/config"
	"github.com/electroniccats/chirpcat/internal/core"
)

func TestNew(t *testing.T) {
	cfg := config.SemtechHALConfig{
		ComType:   "USB",
		ComPath:   "/dev/ttyACM0",
		GatewayID: "test-gateway",
	}

	b := New(cfg)
	if b == nil {
		t.Fatal("expected backend, got nil")
	}

	if b.Name() != "semtech-hal" {
		t.Errorf("expected name semtech-hal, got %s", b.Name())
	}
}

func TestBackend_Status(t *testing.T) {
	cfg := config.SemtechHALConfig{
		ComType: "USB",
		ComPath: "/dev/ttyACM0",
	}

	b := New(cfg)
	status := b.Status()

	if status.Name != "semtech-hal" {
		t.Errorf("expected name semtech-hal, got %s", status.Name)
	}

	if status.Running {
		t.Error("expected backend to not be running initially")
	}
}

func TestBackend_Start_ReturnsError(t *testing.T) {
	cfg := config.SemtechHALConfig{
		ComType: "USB",
		ComPath: "/dev/ttyACM0",
	}

	b := New(cfg)
	ctx := context.Background()
	eventChan := make(chan *core.PacketEvent, 1)

	err := b.Start(ctx, eventChan)
	if err == nil {
		t.Error("expected error when starting without libloragw")
	}
}

func TestBackend_Stop(t *testing.T) {
	cfg := config.SemtechHALConfig{
		ComType: "USB",
		ComPath: "/dev/ttyACM0",
	}

	b := New(cfg)
	ctx := context.Background()

	err := b.Stop(ctx)
	if err != nil {
		t.Errorf("unexpected error on stop: %v", err)
	}
}
