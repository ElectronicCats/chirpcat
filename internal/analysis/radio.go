// Package analysis turns captured packets into per-device behaviour and
// checks it against the 902-928 MHz rules and the LoRaWAN US902-928
// regional parameters.
//
// Sources for the numbers in this package:
//   - FCC 47 CFR 15.247(a)(1)(i): hopping channels under 250 kHz need at
//     least 50 channels and at most 0.4 s on any channel per 20 s.
//   - Mexico IFT-008-2015 numeral 4.2.1, Cuadro 2: the same limits.
//   - LoRa Alliance RP002-1.0.3 section 2.5: channel plan, data rates,
//     maximum payload sizes, Join-Request rules.
//   - LoRaWAN 1.0.2 section 7: retransmission back-off.
//   - Semtech SX1276/77/78/79 datasheet section 4.1.1.7: time on air.
package analysis

import (
	"math"
	"time"
)

// DwellLimit is the maximum time a frequency hopping transmitter may occupy
// one channel within DwellWindow (FCC 15.247(a)(1)(i); IFT-008-2015 Cuadro 2).
const (
	DwellLimit  = 400 * time.Millisecond
	DwellWindow = 20 * time.Second
)

// LoRaWAN uplink PHY settings (RP002-1.0.3 section 3: 8 symbol preamble,
// explicit header, CRC on uplinks).
const (
	preambleSymbols = 8
	headerEnabled   = true
	uplinkCRC       = true
)

// TimeOnAir returns the on-air duration of a LoRa packet with a payload of
// payloadLen bytes, using the SX1276 datasheet formula (section 4.1.1.7).
// Low data rate optimisation is assumed on when the symbol time exceeds
// 16 ms, as the datasheet mandates. codingRate is "4/5" to "4/8"; anything
// else is treated as 4/5.
func TimeOnAir(sf int, bwHz uint32, codingRate string, payloadLen int) time.Duration {
	if sf < 5 || sf > 12 || bwHz == 0 {
		return 0
	}
	tSym := math.Pow(2, float64(sf)) / float64(bwHz) // seconds
	de := 0.0
	if tSym > 0.016 {
		de = 1
	}
	ih := 0.0
	if !headerEnabled {
		ih = 1
	}
	crc := 0.0
	if uplinkCRC {
		crc = 1
	}
	cr := codingRateIndex(codingRate)

	num := float64(8*payloadLen) - 4*float64(sf) + 28 + 16*crc - 20*ih
	den := 4 * (float64(sf) - 2*de)
	nPayload := 8 + math.Max(math.Ceil(num/den)*float64(cr+4), 0)
	total := (float64(preambleSymbols) + 4.25 + nPayload) * tSym
	return time.Duration(math.Round(total * float64(time.Second)))
}

// codingRateIndex maps "4/5".."4/8" to the datasheet's CR value 1..4.
func codingRateIndex(codingRate string) int {
	switch codingRate {
	case "4/6":
		return 2
	case "4/7":
		return 3
	case "4/8":
		return 4
	default:
		return 1
	}
}

// US915 uplink channel plan (RP002-1.0.3 section 2.5.2).
const (
	us915First125kHz = 902300000
	us915Step125kHz  = 200000
	us915First500kHz = 903000000
	us915Step500kHz  = 1600000
	// channelToleranceHz allows for rounding in the frequency a backend reports.
	channelToleranceHz = 10000
)

// US915UplinkChannel returns the US902-928 uplink channel number (0-63 for
// 125 kHz, 64-71 for 500 kHz) for a frequency and bandwidth.
func US915UplinkChannel(freqHz uint64, bwHz uint32) (int, bool) {
	switch bwHz {
	case 125000:
		return channelIndex(freqHz, us915First125kHz, us915Step125kHz, 64, 0)
	case 500000:
		return channelIndex(freqHz, us915First500kHz, us915Step500kHz, 8, 64)
	}
	return 0, false
}

func channelIndex(freqHz uint64, first, step int64, count, offset int) (int, bool) {
	d := int64(freqHz) - first
	if d < -channelToleranceHz {
		return 0, false
	}
	n := (d + step/2) / step
	if n < 0 || n >= int64(count) {
		return 0, false
	}
	off := d - n*step
	if off < -channelToleranceHz || off > channelToleranceHz {
		return 0, false
	}
	return int(n) + offset, true
}

// SubBand returns the 1-based sub-band (block of eight 125 kHz channels plus
// one 500 kHz channel) that a channel number belongs to.
func SubBand(channel int) int {
	if channel >= 64 {
		return channel - 64 + 1
	}
	return channel/8 + 1
}

// UplinkDataRate returns the US902-928 uplink data rate for a spreading
// factor and bandwidth, or -1 when the combination is not a LoRaWAN uplink
// data rate (RP002-1.0.3 Table 16).
func UplinkDataRate(sf int, bwHz uint32) int {
	switch {
	case bwHz == 125000 && sf >= 7 && sf <= 10:
		return 10 - sf
	case bwHz == 500000 && sf == 8:
		return 4
	}
	return -1
}

// DataRateParams is the inverse of UplinkDataRate for DR0-DR4.
func DataRateParams(dr int) (sf int, bwHz uint32) {
	switch {
	case dr >= 0 && dr <= 3:
		return 10 - dr, 125000
	case dr == 4:
		return 8, 500000
	}
	return 0, 0
}

// MaxMACPayload returns the maximum MACPayload size in bytes for an uplink
// data rate (RP002-1.0.3 Table 21, not repeater compatible, which is the
// larger of the two tables).
func MaxMACPayload(dr int) (int, bool) {
	switch dr {
	case 0:
		return 19, true
	case 1:
		return 61, true
	case 2:
		return 133, true
	case 3, 4:
		return 250, true
	}
	return 0, false
}
