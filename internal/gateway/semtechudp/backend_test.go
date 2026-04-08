package semtechudp

import (
	"testing"

	"github.com/electroniccats/chirpcat/internal/config"
)

func TestNew(t *testing.T) {
	cfg := config.SemtechUDPConfig{
		ListenAddress: "0.0.0.0",
		ListenPort:    1700,
	}

	b := New(cfg)
	if b == nil {
		t.Fatal("expected backend, got nil")
	}

	if b.Name() != "semtech-udp" {
		t.Errorf("expected name semtech-udp, got %s", b.Name())
	}
}

func TestBackend_Status(t *testing.T) {
	cfg := config.SemtechUDPConfig{
		ListenAddress: "0.0.0.0",
		ListenPort:    1700,
	}

	b := New(cfg)
	status := b.Status()

	if status.Name != "semtech-udp" {
		t.Errorf("expected name semtech-udp, got %s", status.Name)
	}

	if status.Running {
		t.Error("expected backend to not be running initially")
	}
}

func TestParseDataRate(t *testing.T) {
	tests := []struct {
		datr     string
		expSF    int
		expBW    uint32
	}{
		{"SF7BW125", 7, 125000},
		{"SF10BW125", 10, 125000},
		{"SF12BW250", 12, 250000},
		{"SF8BW500", 8, 500000},
		{"invalid", 7, 125000}, // defaults
	}

	for _, tt := range tests {
		sf, bw := parseDataRate(tt.datr)
		if sf != tt.expSF {
			t.Errorf("parseDataRate(%s): expected SF %d, got %d", tt.datr, tt.expSF, sf)
		}
		if bw != tt.expBW {
			t.Errorf("parseDataRate(%s): expected BW %d, got %d", tt.datr, tt.expBW, bw)
		}
	}
}
