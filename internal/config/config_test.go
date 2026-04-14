package config

import (
	"testing"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()

	if cfg.Core.DataDir != "./data" {
		t.Errorf("expected DataDir ./data, got %s", cfg.Core.DataDir)
	}

	if cfg.Gateway.Backend != "semtech-udp" {
		t.Errorf("expected default backend semtech-udp, got %s", cfg.Gateway.Backend)
	}

	if cfg.API.ListenAddress != "0.0.0.0:8080" {
		t.Errorf("expected API address 0.0.0.0:8080, got %s", cfg.API.ListenAddress)
	}

	if cfg.Dispatcher.TransmitEnabled != false {
		t.Errorf("transmit should be disabled by default")
	}
}

func TestLoad_NonExistent(t *testing.T) {
	_, err := Load("/nonexistent/path/config.yaml")
	if err == nil {
		t.Error("expected error for non-existent file")
	}
}

func TestLoadFromString_Empty(t *testing.T) {
	cfg, err := LoadFromString("")
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	if cfg == nil {
		t.Error("config should not be nil")
	}
}

func TestSemtechUDPConfig_Defaults(t *testing.T) {
	cfg := DefaultConfig()

	if cfg.Gateway.SemtechUDP.ListenPort != 1700 {
		t.Errorf("expected ListenPort 1700, got %d", cfg.Gateway.SemtechUDP.ListenPort)
	}

	if cfg.Gateway.SemtechUDP.ListenAddress != "0.0.0.0" {
		t.Errorf("expected ListenAddress 0.0.0.0, got %s", cfg.Gateway.SemtechUDP.ListenAddress)
	}
}

func TestSemtechHALConfig_Defaults(t *testing.T) {
	cfg := DefaultConfig()

	if cfg.Gateway.SemtechHAL.ComType != "USB" {
		t.Errorf("expected ComType USB, got %s", cfg.Gateway.SemtechHAL.ComType)
	}

	if cfg.Gateway.SemtechHAL.ComPath != "/dev/ttyACM0" {
		t.Errorf("expected ComPath /dev/ttyACM0, got %s", cfg.Gateway.SemtechHAL.ComPath)
	}

	if !cfg.Gateway.SemtechHAL.Sweep.Enabled {
		t.Error("expected sweep enabled by default")
	}

	if cfg.Gateway.SemtechHAL.Sweep.DwellTimeMs != 3000 {
		t.Errorf("expected DwellTimeMs 3000, got %d", cfg.Gateway.SemtechHAL.Sweep.DwellTimeMs)
	}
}

func TestDetectorConfig_Defaults(t *testing.T) {
	cfg := DefaultConfig()

	if cfg.Detector.MinPacketsForTarget <= 0 {
		t.Error("MinPacketsForTarget should be positive")
	}

	if cfg.Detector.ScoreThreshold <= 0 {
		t.Error("ScoreThreshold should be positive")
	}
}

func TestLoadFromString_Valid(t *testing.T) {
	yaml := `
core:
  data_dir: "/custom/data"
gateway:
  backend: "concentratord"
api:
  listen_address: "127.0.0.1:9000"
`
	cfg, err := LoadFromString(yaml)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Core.DataDir != "/custom/data" {
		t.Errorf("expected /custom/data, got %s", cfg.Core.DataDir)
	}

	if cfg.Gateway.Backend != "concentratord" {
		t.Errorf("expected concentratord, got %s", cfg.Gateway.Backend)
	}

	if cfg.API.ListenAddress != "127.0.0.1:9000" {
		t.Errorf("expected 127.0.0.1:9000, got %s", cfg.API.ListenAddress)
	}
}
