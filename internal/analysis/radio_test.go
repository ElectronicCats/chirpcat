package analysis

import (
	"math"
	"testing"
	"time"
)

func ms(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

// Expected values are worked by hand from the SX1276 datasheet formula
// (section 4.1.1.7), 8 preamble symbols, explicit header, CRC on.
func TestTimeOnAirMatchesDatasheetFormula(t *testing.T) {
	cases := []struct {
		name string
		sf   int
		bw   uint32
		cr   string
		pl   int
		want float64 // ms
	}{
		// Ts=8.192ms, n=8+ceil(188/40)*5=33, (33+12.25)*8.192
		{"SF10 125k 23B", 10, 125000, "4/5", 23, 370.688},
		// Ts=1.024ms, n=8+ceil(200/28)*5=48, (48+12.25)*1.024
		{"SF7 125k 23B", 7, 125000, "4/5", 23, 61.696},
		// Ts=32.768ms so DE=1, n=8+ceil(180/40)*5=33, (33+12.25)*32.768
		{"SF12 125k 23B", 12, 125000, "4/5", 23, 1482.752},
		// Ts=0.512ms, n=8+ceil(196/32)*5=43, (43+12.25)*0.512
		{"SF8 500k 23B", 8, 500000, "4/5", 23, 28.288},
		// coding rate 4/8: n=8+ceil(188/40)*8=48, (48+12.25)*8.192
		{"SF10 125k 23B CR4/8", 10, 125000, "4/8", 23, 493.568},
	}
	for _, c := range cases {
		got := ms(TimeOnAir(c.sf, c.bw, c.cr, c.pl))
		if math.Abs(got-c.want) > 0.001 {
			t.Errorf("%s: TimeOnAir = %.3f ms, want %.3f ms", c.name, got, c.want)
		}
	}
}

// RP002-1.0.3 section 2.5.6 says the maximum MACPayload size per data rate is
// derived from the maximum allowed transmission time, and section 2.5.3 gives
// that time as 400 ms. So the largest allowed frame must fit in 400 ms and a
// frame one byte longer must not. This ties the airtime formula (Semtech) to
// the payload table (LoRa Alliance), two independent sources.
func TestMaxPayloadIsTheLargestFrameUnder400ms(t *testing.T) {
	for dr := 0; dr <= 2; dr++ {
		sf, bw := DataRateParams(dr)
		m, ok := MaxMACPayload(dr)
		if !ok {
			t.Fatalf("DR%d: no max payload", dr)
		}
		phy := 1 + m + 4 // MHDR + MACPayload + MIC
		if got := TimeOnAir(sf, bw, "4/5", phy); got > DwellLimit {
			t.Errorf("DR%d: %d byte frame takes %.1f ms, over the 400 ms limit", dr, phy, ms(got))
		}
		if got := TimeOnAir(sf, bw, "4/5", phy+1); got <= DwellLimit {
			t.Errorf("DR%d: %d byte frame takes %.1f ms, expected over 400 ms", dr, phy+1, ms(got))
		}
	}
}

func TestUS915ChannelNumbers(t *testing.T) {
	cases := []struct {
		freq    uint64
		bw      uint32
		ch      int
		subBand int
		ok      bool
	}{
		{902300000, 125000, 0, 1, true},
		{903900000, 125000, 8, 2, true},
		{905300000, 125000, 15, 2, true},
		{914900000, 125000, 63, 8, true},
		{903000000, 500000, 64, 1, true},
		{904600000, 500000, 65, 2, true},
		{914200000, 500000, 71, 8, true},
		{902400000, 125000, 0, 0, false}, // between channels
		{915100000, 125000, 0, 0, false}, // above channel 63
		{868100000, 125000, 0, 0, false}, // not US915
	}
	for _, c := range cases {
		ch, ok := US915UplinkChannel(c.freq, c.bw)
		if ok != c.ok {
			t.Errorf("%d Hz/%d: ok = %v, want %v", c.freq, c.bw, ok, c.ok)
			continue
		}
		if !ok {
			continue
		}
		if ch != c.ch {
			t.Errorf("%d Hz/%d: channel = %d, want %d", c.freq, c.bw, ch, c.ch)
		}
		if sb := SubBand(ch); sb != c.subBand {
			t.Errorf("channel %d: sub-band = %d, want %d", ch, sb, c.subBand)
		}
	}
}

func TestUplinkDataRate(t *testing.T) {
	cases := []struct {
		sf   int
		bw   uint32
		want int
	}{
		{10, 125000, 0}, {9, 125000, 1}, {8, 125000, 2}, {7, 125000, 3},
		{8, 500000, 4},
		{12, 125000, -1}, {7, 500000, -1}, {6, 125000, -1},
	}
	for _, c := range cases {
		if got := UplinkDataRate(c.sf, c.bw); got != c.want {
			t.Errorf("SF%d/%d: DR = %d, want %d", c.sf, c.bw, got, c.want)
		}
	}
}
