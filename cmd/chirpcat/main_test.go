package main

import (
	"testing"

	"github.com/electroniccats/chirpcat/internal/config"
	"github.com/electroniccats/chirpcat/internal/gateway"
)

func TestResolveBackendNames_SingleBackend(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Gateway.Backend = "semtech-hal"
	cfg.Gateway.Backends = nil

	names := resolveBackendNames(cfg)
	if len(names) != 1 || names[0] != "semtech-hal" {
		t.Fatalf("expected [semtech-hal], got %v", names)
	}
}

func TestResolveBackendNames_ListTakesPrecedence(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Gateway.Backend = "semtech-udp"
	cfg.Gateway.Backends = []string{"semtech-hal", "semtech-udp"}

	names := resolveBackendNames(cfg)
	if len(names) != 2 || names[0] != "semtech-hal" || names[1] != "semtech-udp" {
		t.Fatalf("expected [semtech-hal semtech-udp], got %v", names)
	}
}

func TestBuildBackend_KnownNames(t *testing.T) {
	cfg := config.DefaultConfig()
	for _, name := range []string{"semtech-udp", "semtech-hal", "concentratord", "basics-station"} {
		backend, msg, err := buildBackend(name, cfg)
		if err != nil {
			t.Fatalf("buildBackend(%q) returned error: %v", name, err)
		}
		if backend == nil {
			t.Fatalf("buildBackend(%q) returned nil backend", name)
		}
		if msg == "" {
			t.Errorf("buildBackend(%q) returned empty log message", name)
		}
	}
}

func TestBuildBackend_Unknown(t *testing.T) {
	cfg := config.DefaultConfig()
	if _, _, err := buildBackend("nope", cfg); err == nil {
		t.Fatal("expected error for unknown backend, got nil")
	}
}

// TestMultiBackend_RAK5146_and_RAK2247 verifies the RAK5146 (semtech-hal) and a
// RAK2247 fed via an SX1301 packet forwarder (semtech-udp) register together as
// two distinct backends in the manager.
func TestMultiBackend_RAK5146_and_RAK2247(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Gateway.Backends = []string{"semtech-hal", "semtech-udp"}

	mgr := gateway.NewManager()
	for _, name := range resolveBackendNames(cfg) {
		backend, _, err := buildBackend(name, cfg)
		if err != nil {
			t.Fatalf("buildBackend(%q): %v", name, err)
		}
		mgr.Register(backend)
	}

	status := mgr.GetStatus()
	if len(status) != 2 {
		t.Fatalf("expected 2 registered backends, got %d: %v", len(status), status)
	}
	if _, ok := status["semtech-hal"]; !ok {
		t.Error("semtech-hal not registered")
	}
	if _, ok := status["semtech-udp"]; !ok {
		t.Error("semtech-udp not registered")
	}
}
