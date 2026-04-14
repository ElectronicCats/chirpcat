package api

import (
	"testing"

	"github.com/electroniccats/chirpcat/internal/config"
)

func TestNewAPI(t *testing.T) {
	cfg := &config.Config{
		API: config.APIConfig{
			ListenAddress: "127.0.0.1:18080",
			Enabled:       true,
		},
	}

	api := NewAPI(cfg, nil, nil, nil)
	if api == nil {
		t.Fatal("expected API instance, got nil")
	}
}

func TestAPI_Routes(t *testing.T) {
	cfg := &config.Config{
		API: config.APIConfig{
			ListenAddress: "127.0.0.1:18080",
			Enabled:       true,
		},
	}

	api := NewAPI(cfg, nil, nil, nil)
	if api.router == nil {
		t.Error("expected router to be initialized")
	}
}
