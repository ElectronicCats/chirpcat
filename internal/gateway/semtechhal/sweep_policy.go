package semtechhal

import "time"

// unlockDryStreaks is how many dwell periods without a packet release a
// locked sub-band when sweep.pause_on_target_ms is 0.
const unlockDryStreaks = 3

// lockHold is how long the sweep stays on a locked sub-band after the last
// packet heard there. sweep.pause_on_target_ms sets it; when that is 0 the
// hold is unlockDryStreaks dwell periods.
func lockHold(pauseOnTargetMs, dwellMs int) time.Duration {
	if pauseOnTargetMs > 0 {
		return time.Duration(pauseOnTargetMs) * time.Millisecond
	}
	return time.Duration(unlockDryStreaks*dwellMs) * time.Millisecond
}

// lockExpired reports whether a locked sub-band has been silent for the
// whole hold time.
func lockExpired(lastPacket, now time.Time, hold time.Duration) bool {
	return now.Sub(lastPacket) >= hold
}
