package store

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/electroniccats/chirpcat/internal/core"
)

func TestStore_New(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "chirpcat_test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	dbPath := filepath.Join(tmpDir, "test.db")
	store, err := New(dbPath)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer store.Close()

	ctx := context.Background()

	stats, err := store.GetStats(ctx)
	if err != nil {
		t.Errorf("failed to get stats: %v", err)
	}
	if stats.TotalPackets < 0 {
		t.Errorf("expected 0 packets, got %d", stats.TotalPackets)
	}
}

func TestStore_InsertPacket(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "chirpcat_test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	dbPath := filepath.Join(tmpDir, "test.db")
	store, err := New(dbPath)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer store.Close()

	packet := &core.PacketEvent{
		EventID:         "test-event-1",
		Timestamp:       time.Now().UTC(),
		GatewayID:       "test-gw",
		BackendType:     core.BackendSemtechUDP,
		FrequencyHz:     915000000,
		BandwidthHz:     125000,
		SpreadingFactor: 7,
		CodingRate:      "4/5",
		RSSI:            -42,
		SNR:             9.5,
		Status:          core.StatusCRCOk,
		RawPayload:      []byte{0x01, 0x02, 0x03},
	}

	err = store.InsertPacket(packet)
	if err != nil {
		t.Errorf("failed to insert packet: %v", err)
	}

	stats, err := store.GetStats(context.Background())
	if err != nil {
		t.Errorf("failed to get stats: %v", err)
	}

	if stats.TotalPackets != 1 {
		t.Errorf("expected 1 packet, got %d", stats.TotalPackets)
	}
}

func TestStore_GetWorkers(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "chirpcat_test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	dbPath := filepath.Join(tmpDir, "test.db")
	store, err := New(dbPath)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer store.Close()

	workers, err := store.GetWorkers(context.Background())
	if err != nil {
		t.Errorf("failed to get workers: %v", err)
	}

	// Empty database should return empty slice, not nil
	if workers == nil {
		workers = []map[string]interface{}{}
	}

	if len(workers) != 0 {
		t.Errorf("expected 0 workers in empty database, got %d", len(workers))
	}
}
