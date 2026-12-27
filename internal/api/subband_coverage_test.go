package api

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/electroniccats/chirpcat/internal/config"
	"github.com/electroniccats/chirpcat/internal/core"
	"github.com/electroniccats/chirpcat/internal/store"
)

func newCoverageAPI(t *testing.T) *API {
	t.Helper()
	db, err := store.New(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	at := time.Date(2026, 12, 27, 4, 30, 0, 0, time.UTC)
	err = db.AddSubBandListen(context.Background(), at, []core.SubBandListen{
		{SubBand: 2, Listened: 30 * time.Minute, Visits: 600, Packets: 10},
		{SubBand: 8, Listened: 90 * time.Minute, Visits: 3, Packets: 3},
	})
	if err != nil {
		t.Fatal(err)
	}
	a := NewAPI(&config.Config{}, db, nil, nil)
	a.setupRoutes()
	return a
}

func TestCoverage_ReportsShareOfTimeAndPacketsPerListenedHour(t *testing.T) {
	a := newCoverageAPI(t)
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/coverage", nil))
	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	var got struct {
		Since              string  `json:"since"`
		TotalListenSeconds float64 `json:"total_listen_seconds"`
		SubBands           []struct {
			SubBand        int      `json:"sub_band"`
			ListenSeconds  float64  `json:"listen_seconds"`
			Share          float64  `json:"share"`
			Visits         int      `json:"visits"`
			Packets        int      `json:"packets"`
			PacketsPerHour *float64 `json:"packets_per_hour"`
		} `json:"sub_bands"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Since != "2026-12-27T04:00:00Z" || got.TotalListenSeconds != 7200 {
		t.Errorf("since = %q, total = %v, want 2026-12-27T04:00:00Z and 7200", got.Since, got.TotalListenSeconds)
	}
	if len(got.SubBands) != 8 {
		t.Fatalf("got %d sub-bands, want all 8 listed", len(got.SubBands))
	}
	sb2, sb8, sb5 := got.SubBands[1], got.SubBands[7], got.SubBands[4]
	if sb2.ListenSeconds != 1800 || sb2.Share != 0.25 || sb2.PacketsPerHour == nil || *sb2.PacketsPerHour != 20 {
		t.Errorf("SB2 = %+v, want 1800 s, share 0.25, 20 packets per listened hour", sb2)
	}
	if sb8.Share != 0.75 || sb8.PacketsPerHour == nil || *sb8.PacketsPerHour != 2 {
		t.Errorf("SB8 = %+v, want share 0.75 and 2 packets per listened hour", sb8)
	}
	if sb5.ListenSeconds != 0 || sb5.PacketsPerHour != nil {
		t.Errorf("SB5 = %+v, want no listening time and no rate", sb5)
	}
}

func TestCoverage_CSVHasOneRowPerHourAndSubBand(t *testing.T) {
	a := newCoverageAPI(t)
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/coverage?format=csv", nil))
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("status = %d, content type = %q", rec.Code, rec.Header().Get("Content-Type"))
	}

	rows, err := csv.NewReader(rec.Body).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("got %d rows, want a header and 2 rows", len(rows))
	}
	if strings.Join(rows[0], ",") != "hour,sub_band,listen_seconds,visits,packets,packets_per_hour" {
		t.Errorf("header = %v", rows[0])
	}
	if strings.Join(rows[1], ",") != "2026-12-27T04:00:00Z,2,1800.0,600,10,20.00" {
		t.Errorf("first row = %v", rows[1])
	}
}
