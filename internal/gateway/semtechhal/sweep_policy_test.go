package semtechhal

import (
	"testing"
	"time"
)

func TestLockHold_UsesPauseOnTargetWhenSet(t *testing.T) {
	if got := lockHold(60000, 3000); got != 60*time.Second {
		t.Errorf("lockHold(60000, 3000) = %v, want 1m0s", got)
	}
}

func TestLockHold_FallsBackToThreeDwellsWhenPauseIsZero(t *testing.T) {
	if got := lockHold(0, 3000); got != 9*time.Second {
		t.Errorf("lockHold(0, 3000) = %v, want 9s", got)
	}
}

func TestLockExpired_OnlyAfterTheHoldHasPassedWithoutAPacket(t *testing.T) {
	last := time.Date(2026, 12, 27, 4, 0, 0, 0, time.UTC)
	hold := 60 * time.Second

	if lockExpired(last, last.Add(59*time.Second), hold) {
		t.Error("lock expired 59 s after the last packet, want it kept for 60 s")
	}
	if !lockExpired(last, last.Add(60*time.Second), hold) {
		t.Error("lock still held 60 s after the last packet, want it released")
	}
}
