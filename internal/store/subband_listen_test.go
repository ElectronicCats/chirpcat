package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/electroniccats/chirpcat/internal/core"
)

func newCoverageStore(t *testing.T) *Store {
	t.Helper()
	s, err := New(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestSubBandListen_AddsUpWithinTheSameHourAndAcrossHours(t *testing.T) {
	s := newCoverageStore(t)
	ctx := context.Background()
	h1 := time.Date(2026, 12, 27, 4, 10, 0, 0, time.UTC)
	h2 := time.Date(2026, 12, 27, 5, 10, 0, 0, time.UTC)

	add := func(at time.Time, l core.SubBandListen) {
		t.Helper()
		if err := s.AddSubBandListen(ctx, at, []core.SubBandListen{l}); err != nil {
			t.Fatal(err)
		}
	}
	add(h1, core.SubBandListen{SubBand: 8, Listened: 30 * time.Second, Visits: 10, Packets: 1})
	add(h1.Add(time.Minute), core.SubBandListen{SubBand: 8, Listened: 30 * time.Second, Visits: 10, Packets: 2})
	add(h2, core.SubBandListen{SubBand: 8, Listened: time.Minute, Visits: 20, Packets: 0})
	add(h2, core.SubBandListen{SubBand: 2, Listened: 3 * time.Second, Visits: 1, Packets: 5})

	hours, err := s.SubBandListenHours(ctx, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(hours) != 3 {
		t.Fatalf("got %d hourly rows, want 3 (SB8 at 04h, SB2 and SB8 at 05h): %+v", len(hours), hours)
	}
	first := hours[0]
	if !first.Hour.Equal(time.Date(2026, 12, 27, 4, 0, 0, 0, time.UTC)) || first.SubBand != 8 ||
		first.Listened != time.Minute || first.Visits != 20 || first.Packets != 3 {
		t.Errorf("first row = %+v, want SB8 at 04:00 with 1m, 20 visits, 3 packets", first)
	}

	totals, since, err := s.SubBandListenTotals(ctx, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if !since.Equal(time.Date(2026, 12, 27, 4, 0, 0, 0, time.UTC)) {
		t.Errorf("since = %v, want the first recorded hour", since)
	}
	bySB := map[int]core.SubBandListen{}
	for _, l := range totals {
		bySB[l.SubBand] = l
	}
	if got := bySB[8]; got.Listened != 2*time.Minute || got.Visits != 40 || got.Packets != 3 {
		t.Errorf("SB8 total = %+v, want 2m, 40 visits, 3 packets", got)
	}
	if got := bySB[2]; got.Listened != 3*time.Second || got.Packets != 5 {
		t.Errorf("SB2 total = %+v, want 3s and 5 packets", got)
	}
}

func TestSubBandListenTotals_OnlyCountFromTheGivenTime(t *testing.T) {
	s := newCoverageStore(t)
	ctx := context.Background()
	old := time.Date(2026, 12, 20, 4, 0, 0, 0, time.UTC)
	recent := time.Date(2026, 12, 27, 4, 0, 0, 0, time.UTC)
	s.AddSubBandListen(ctx, old, []core.SubBandListen{{SubBand: 1, Listened: time.Hour, Visits: 1}})
	s.AddSubBandListen(ctx, recent, []core.SubBandListen{{SubBand: 1, Listened: time.Minute, Visits: 1}})

	totals, _, err := s.SubBandListenTotals(ctx, recent.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(totals) != 1 || totals[0].Listened != time.Minute {
		t.Errorf("totals = %+v, want only the recent minute", totals)
	}
}

func TestSubBandListenTotals_EmptyStoreGivesNoRows(t *testing.T) {
	s := newCoverageStore(t)

	totals, since, err := s.SubBandListenTotals(context.Background(), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(totals) != 0 || !since.IsZero() {
		t.Errorf("totals = %+v since %v, want nothing", totals, since)
	}
}

func TestGetStats_OnAClosedDatabaseReturnsAnErrorInsteadOfPanicking(t *testing.T) {
	s, err := New(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	s.Close()

	if _, err := s.GetStats(context.Background()); err == nil {
		t.Error("GetStats on a closed database returned no error")
	}
}
