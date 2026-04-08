package detector

import (
	"context"
	"testing"
	"time"

	"github.com/electroniccats/chirpcat/internal/config"
	 "github.com/electroniccats/chirpcat/internal/core"
)

func TestDetector_New(t *testing.T) {
	cfg := &config.DetectorConfig{
	 MinPacketsForTarget:   3,
        ScoreThreshold:        50,
        JoinDetectionEnabled:  true,
        BurstDetectionEnabled: true,
    }

    det := NewDetector(cfg, nil)
    if det == nil {
        t.Fatal("expected detector, got nil")
    }
}

func TestDetector_ProcessPacket(t *testing.T) {
    cfg := &config.DetectorConfig{
        MinPacketsForTarget:   2,
        ScoreThreshold:        50,
        JoinDetectionEnabled:  true,
        BurstDetectionEnabled: true,
    }

    det := NewDetector(cfg, nil)
    ctx := context.Background()
    packetChan := make(chan *core.PacketEvent, 10)
    defer close(packetChan)

    err := det.Start(ctx, packetChan)
    if err != nil {
        t.Fatalf("failed to start detector: %v", err)
    }
    defer det.Stop(ctx)

    // Send a packet
    packet := &core.PacketEvent{
        EventID:         "test-1",
        Timestamp:       time.Now().UTC(),
        FrequencyHz:     915000000,
        SpreadingFactor: 7,
        BandwidthHz:     125000,
        RSSI:             -50,
    }

    packetChan <- packet
    time.Sleep(100 * time.Millisecond)

    // Detector should process without panic
}
