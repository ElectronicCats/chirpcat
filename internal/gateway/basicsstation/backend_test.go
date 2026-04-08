package basicsstation

import (
	"testing"

	"github.com/electroniccats/chirpcat/internal/config"
)

func TestNew(t *testing.T) {
	cfg := config.BasicsStationConfig{
		LNSURL:    "wss://localhost:5001",
		GatewayID: "test-gateway",
	}

	b := New(cfg)
	if b == nil {
		t.Fatal("expected backend, got nil")
	}

	if b.Name() != "basics-station" {
		t.Errorf("expected name basics-station, got %s", b.Name())
	}
}

func TestBackend_Status(t *testing.T) {
	cfg := config.BasicsStationConfig{
		LNSURL:    "wss://localhost:5001",
		GatewayID: "test-gateway",
	}

	b := New(cfg)
	status := b.Status()

	if status.Name != "basics-station" {
		t.Errorf("expected name basics-station, got %s", status.Name)
	}
}

func TestDrToSFBW(t *testing.T) {
	b := &Backend{}
	tests := []struct {
		dr    int
		expSF int
		expBW uint32
	}{
		{0, 10, 125000},
		{1, 9, 125000},
		{2, 8, 125000},
		{3, 7, 125000},
		{4, 8, 500000},
		{5, 7, 500000},
	}

	for _, tt := range tests {
		sf, bw := b.drToSFBW(tt.dr)
		if sf != tt.expSF {
			t.Errorf("drToSFBW(%d): expected SF %d, got %d", tt.dr, tt.expSF, sf)
		}
		if bw != tt.expBW {
			t.Errorf("drToSFBW(%d): expected BW %d, got %d", tt.dr, tt.expBW, bw)
		}
	}
}
