package semtechhal

import (
	"testing"
	"time"
)

func TestListenClock_AddsUpTheTimeSpentOnEachSubBand(t *testing.T) {
	t0 := time.Date(2026, 12, 27, 4, 0, 0, 0, time.UTC)
	var c listenClock

	c.start(1, t0)
	c.stop(t0.Add(3 * time.Second))
	// 500 ms of retune: nobody is listening.
	c.start(2, t0.Add(3500*time.Millisecond))
	c.stop(t0.Add(6500 * time.Millisecond))
	c.start(1, t0.Add(7*time.Second))
	c.stop(t0.Add(10 * time.Second))

	listened, visits := c.totals(t0.Add(time.Minute))
	if listened[1] != 6*time.Second || visits[1] != 2 {
		t.Errorf("SB1: %v in %d visits, want 6s in 2", listened[1], visits[1])
	}
	if listened[2] != 3*time.Second || visits[2] != 1 {
		t.Errorf("SB2: %v in %d visits, want 3s in 1", listened[2], visits[2])
	}
}

func TestListenClock_CountsTheStayThatIsStillOpen(t *testing.T) {
	t0 := time.Date(2026, 12, 27, 4, 0, 0, 0, time.UTC)
	var c listenClock
	c.start(8, t0)

	listened, visits := c.totals(t0.Add(90 * time.Second))
	if listened[8] != 90*time.Second || visits[8] != 1 {
		t.Errorf("SB8: %v in %d visits, want 1m30s in 1", listened[8], visits[8])
	}
}

func TestListenClock_StopWithoutStartChangesNothing(t *testing.T) {
	var c listenClock
	c.stop(time.Date(2026, 12, 27, 4, 0, 0, 0, time.UTC))

	listened, visits := c.totals(time.Date(2026, 12, 27, 5, 0, 0, 0, time.UTC))
	for sb := 1; sb <= 8; sb++ {
		if listened[sb] != 0 || visits[sb] != 0 {
			t.Errorf("SB%d: %v in %d visits, want nothing", sb, listened[sb], visits[sb])
		}
	}
}
