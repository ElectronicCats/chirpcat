package analysis_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/electroniccats/chirpcat/internal/analysis"
	"github.com/electroniccats/chirpcat/internal/core"
	"github.com/electroniccats/chirpcat/internal/store"
)

// TestCapture runs the analyzer over a real capture database. It is skipped
// unless CHIRPCAT_CAPTURE_DB points at one. It opens the database through the
// store, which may add missing columns and indexes, so point it at a copy.
func TestCapture(t *testing.T) {
	path := os.Getenv("CHIRPCAT_CAPTURE_DB")
	if path == "" {
		t.Skip("CHIRPCAT_CAPTURE_DB not set")
	}
	db, err := store.New(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	a := analysis.New()
	start := time.Now()
	a.BeginBootstrap()
	err = db.ForEachPacket(context.Background(), func(e *core.PacketEvent) error {
		a.Replay(e)
		return nil
	})
	a.EndBootstrap()
	if err != nil {
		t.Fatal(err)
	}
	o := a.Overview()
	out, _ := json.MarshalIndent(o, "", "  ")
	t.Logf("replayed %d packets in %s\n%s", o.Packets, time.Since(start), out)
	if dump := os.Getenv("CHIRPCAT_CAPTURE_DUMP"); dump != "" {
		devs, _ := a.Query(analysis.DeviceQuery{Sort: "packets", Limit: 15})
		all := map[string]interface{}{"top_devices": devs, "findings": a.Findings()}
		b, _ := json.Marshal(all)
		os.WriteFile(dump, b, 0644)
	}
}
