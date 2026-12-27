package core

import "time"

// SubBandListen is how long a radio listened on one US915 sub-band and what
// it heard there. Without the listening time, packet counts of different
// sub-bands cannot be compared: a sweeping radio hears each one only part of
// the time.
type SubBandListen struct {
	// Hour is the start of the UTC hour the figures belong to. Zero when
	// they are totals.
	Hour time.Time

	// SubBand is 1 to 8.
	SubBand int

	// Listened is the time the radio was receiving on the sub-band. Time
	// spent changing sub-band is not included.
	Listened time.Duration

	// Visits is how many separate stays make up Listened.
	Visits int

	// Packets is every frame the radio returned there, CRC errors included.
	Packets int
}
