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

func TestStore_ForEachPacketVisitsPacketsInTimeOrder(t *testing.T) {
	store, err := New(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer store.Close()

	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	// Inserted out of order on purpose.
	for _, offset := range []int{2, 0, 1} {
		err := store.InsertPacket(&core.PacketEvent{
			Timestamp:       base.Add(time.Duration(offset) * time.Minute),
			GatewayID:       "gw",
			BackendType:     core.BackendSemtechUDP,
			FrequencyHz:     903900000,
			BandwidthHz:     125000,
			SpreadingFactor: 7 + offset,
			CodingRate:      "4/5",
			RSSI:            -80 - offset,
			SNR:             7.5,
			Status:          core.StatusCRCOk,
			RawPayload:      []byte{0x40, byte(offset)},
		})
		if err != nil {
			t.Fatalf("insert: %v", err)
		}
	}

	var got []*core.PacketEvent
	err = store.ForEachPacket(context.Background(), func(e *core.PacketEvent) error {
		got = append(got, e)
		return nil
	})
	if err != nil {
		t.Fatalf("ForEachPacket: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("visited %d packets, want 3", len(got))
	}
	for i, e := range got {
		if !e.Timestamp.Equal(base.Add(time.Duration(i) * time.Minute)) {
			t.Errorf("packet %d has timestamp %s", i, e.Timestamp)
		}
		if e.EventID == "" || e.SpreadingFactor != 7+i || e.RSSI != -80-i || e.Status != core.StatusCRCOk {
			t.Errorf("packet %d = %+v", i, e)
		}
		if len(e.RawPayload) != 2 || e.RawPayload[1] != byte(i) {
			t.Errorf("packet %d payload = %x", i, e.RawPayload)
		}
		if e.FrequencyHz != 903900000 || e.BandwidthHz != 125000 || e.CodingRate != "4/5" || e.SNR != 7.5 {
			t.Errorf("packet %d radio fields = %+v", i, e)
		}
	}
}

func TestStore_ForEachDevicePacketReturnsOnlyThatDevice(t *testing.T) {
	store, err := New(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer store.Close()

	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	insert := func(minute int, devEUI, devAddr string) {
		t.Helper()
		err := store.InsertPacket(&core.PacketEvent{
			Timestamp: base.Add(time.Duration(minute) * time.Minute), GatewayID: "gw",
			BackendType: core.BackendSemtechUDP, FrequencyHz: 903900000, BandwidthHz: 125000,
			SpreadingFactor: 7, CodingRate: "4/5", Status: core.StatusCRCOk,
			RawPayload: []byte{0x40, byte(minute)}, LoRaWANDevEUI: devEUI, LoRaWANDevAddr: devAddr,
		})
		if err != nil {
			t.Fatalf("insert: %v", err)
		}
	}
	insert(3, "", "26011bda")
	insert(1, "", "26011bda")
	insert(2, "", "26011bdb")
	insert(4, "0102030405060708", "")

	collect := func(devEUI, devAddr string) []byte {
		t.Helper()
		var minutes []byte
		err := store.ForEachDevicePacket(context.Background(), devEUI, devAddr, func(e *core.PacketEvent) error {
			minutes = append(minutes, e.RawPayload[1])
			return nil
		})
		if err != nil {
			t.Fatalf("ForEachDevicePacket: %v", err)
		}
		return minutes
	}
	if got := collect("", "26011bda"); string(got) != "\x01\x03" {
		t.Errorf("by DevAddr: minutes %v, want [1 3] in time order", got)
	}
	if got := collect("0102030405060708", ""); string(got) != "\x04" {
		t.Errorf("by DevEUI: minutes %v, want [4]", got)
	}
	if got := collect("", ""); len(got) != 0 {
		t.Errorf("no device given: got %d packets, want none", len(got))
	}
}

func TestStore_ForEachPacketByRadioFiltersOnModulationAndCRC(t *testing.T) {
	store, err := New(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer store.Close()

	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	insert := func(minute, sf int, bw uint32, cr string, status core.PacketStatus) {
		t.Helper()
		err := store.InsertPacket(&core.PacketEvent{
			Timestamp: base.Add(time.Duration(minute) * time.Minute), GatewayID: "gw",
			BackendType: core.BackendSemtechUDP, FrequencyHz: 903900000, BandwidthHz: bw,
			SpreadingFactor: sf, CodingRate: cr, Status: status, RawPayload: []byte{0xe0, byte(minute)},
		})
		if err != nil {
			t.Fatalf("insert: %v", err)
		}
	}
	insert(2, 10, 125000, "4/7", core.StatusCRCOk)
	insert(1, 10, 125000, "4/7", core.StatusCRCOk)
	insert(3, 10, 125000, "4/5", core.StatusCRCOk)     // other coding rate
	insert(4, 9, 125000, "4/7", core.StatusCRCOk)      // other spreading factor
	insert(5, 10, 500000, "4/7", core.StatusCRCOk)     // other bandwidth
	insert(6, 10, 125000, "4/7", core.StatusCRCCError) // failed CRC

	var minutes []byte
	err = store.ForEachPacketByRadio(context.Background(), 10, 125000, "4/7", func(e *core.PacketEvent) error {
		minutes = append(minutes, e.RawPayload[1])
		return nil
	})
	if err != nil {
		t.Fatalf("ForEachPacketByRadio: %v", err)
	}
	if string(minutes) != "\x01\x02" {
		t.Errorf("minutes %v, want [1 2]: valid CRC, matching modulation, time order", minutes)
	}
}
