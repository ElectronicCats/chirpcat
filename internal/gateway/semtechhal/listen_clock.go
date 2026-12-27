package semtechhal

import "time"

// listenClock adds up how long the radio has been receiving on each
// sub-band. The time between stop and the next start (the retune) is not
// counted. Indexes are sub-bands 1 to 8; [0] is unused.
type listenClock struct {
	band     int // sub-band of the stay in progress, 0 when not listening
	since    time.Time
	listened [9]time.Duration
	visits   [9]int
}

// start opens a stay on a sub-band, closing one still in progress.
func (c *listenClock) start(band int, now time.Time) {
	c.stop(now)
	if band < 1 || band > 8 {
		return
	}
	c.band = band
	c.since = now
	c.visits[band]++
}

// stop closes the stay in progress, if any.
func (c *listenClock) stop(now time.Time) {
	if c.band == 0 {
		return
	}
	if d := now.Sub(c.since); d > 0 {
		c.listened[c.band] += d
	}
	c.band = 0
}

// totals returns the listening time and visits per sub-band, counting the
// stay in progress up to now.
func (c *listenClock) totals(now time.Time) ([9]time.Duration, [9]int) {
	listened := c.listened
	if c.band != 0 {
		if d := now.Sub(c.since); d > 0 {
			listened[c.band] += d
		}
	}
	return listened, c.visits
}
