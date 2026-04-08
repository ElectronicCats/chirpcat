package ui

import (
	"testing"

	"github.com/electroniccats/chirpcat/internal/config"
)

func TestNew(t *testing.T) {
	cfg := &config.Config{
		API: config.APIConfig{
			ListenAddress: "127.0.0.1:18080",
		},
	}

	ui := New(cfg, nil)
	if ui == nil {
		t.Fatal("expected UI instance, got nil")
	}
}
