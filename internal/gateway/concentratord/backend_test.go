package concentratord

import (
	"testing"

	"github.com/electroniccats/chirpcat/internal/config"
)

func TestNew(t *testing.T) {
	cfg := config.ConcentratordConfig{
		EventURL:   "ipc:///tmp/test",
		CommandURL: "ipc:///tmp/test_cmd",
	}

	b := New(cfg)
	if b == nil {
		t.Fatal("expected backend, got nil")
	}

	if b.Name() != "concentratord" {
		t.Errorf("expected name concentratord, got %s", b.Name())
	}
}

func TestBackend_Status(t *testing.T) {
	cfg := config.ConcentratordConfig{
		EventURL:   "ipc:///tmp/test",
		CommandURL: "ipc:///tmp/test_cmd",
	}

	b := New(cfg)
	status := b.Status()

	if status.Name != "concentratord" {
		t.Errorf("expected name concentratord, got %s", status.Name)
	}
}

func TestDrToSF(t *testing.T) {
	b := &Backend{}
	tests := []struct {
		dr   int
		expSF int
	}{
		{0, 12},
		{1, 11},
		{2, 10},
		{3, 9},
		{4, 8},
		{5, 7},
		{6, 7}, // FSK
		{99, 7}, // default
	}

	for _, tt := range tests {
		sf := b.drToSF(tt.dr)
		if sf != tt.expSF {
			t.Errorf("drToSF(%d): expected %d, got %d", tt.dr, tt.expSF, sf)
		}
	}
}

func TestDrToBW(t *testing.T) {
	b := &Backend{}
	tests := []struct {
		dr    int
		expBW uint32
	}{
		{0, 125000},
		{1, 125000},
		{5, 125000},
		{6, 50000}, // FSK
		{99, 125000}, // default
	}

	for _, tt := range tests {
		bw := b.drToBW(tt.dr)
		if bw != tt.expBW {
			t.Errorf("drToBW(%d): expected %d, got %d", tt.dr, tt.expBW, bw)
		}
	}
}

func TestSfBWToDR(t *testing.T) {
	b := &Backend{}
	tests := []struct {
		sf    int
		bw    uint32
		expDR int
	}{
		{12, 125000, 0},
		{11, 125000, 1},
		{10, 125000, 2},
		{9, 125000, 3},
		{8, 125000, 4},
		{7, 125000, 5},
	}

	for _, tt := range tests {
		dr := b.sfBWToDR(tt.sf, tt.bw)
		if dr != tt.expDR {
			t.Errorf("sfBWToDR(%d, %d): expected %d, got %d", tt.sf, tt.bw, tt.expDR, dr)
		}
	}
}
