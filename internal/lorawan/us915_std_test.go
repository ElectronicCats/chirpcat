package lorawan

import "testing"

// RP002-1.0.3 section 2.5.2: the eight 500 kHz uplink channels start at
// 903.0 MHz and step by 1.6 MHz. The 500 kHz channel of a sub-band is
// received on RF chain 0 at US915LoRaStdIFOffset from its centre.
func TestLoRaStdOffsetLandsOnThe500kHzChannelOfEverySubBand(t *testing.T) {
	for i, sb := range US915SubBands() {
		want := uint32(903000000 + 1600000*i)
		got := uint32(int64(sb.RF0CenterHz) + int64(US915LoRaStdIFOffset()))
		if got != want {
			t.Errorf("sub-band %d: RF0 centre %d + offset = %d, want %d", sb.Index, sb.RF0CenterHz, got, want)
		}
		if ch := US915UplinkChannels500k()[i]; ch.FrequencyHz != want {
			t.Errorf("sub-band %d: 500 kHz channel table says %d, want %d", sb.Index, ch.FrequencyHz, want)
		}
	}
}

// The 125 kHz channels of a sub-band must be reachable with the multi-SF IF
// offsets: RF chain centre + offset = 902.3 MHz + 200 kHz * channel.
func TestMultiSFOffsetsLandOnThe125kHzChannelsOfEverySubBand(t *testing.T) {
	offsets, chains := US915IFOffsets(), US915IFRFChain()
	for i, sb := range US915SubBands() {
		for c := 0; c < 8; c++ {
			centre := sb.RF0CenterHz
			if chains[c] == 1 {
				centre = sb.RF1CenterHz
			}
			want := uint32(902300000 + 200000*(8*i+c))
			if got := uint32(int64(centre) + int64(offsets[c])); got != want {
				t.Errorf("sub-band %d channel %d: got %d Hz, want %d Hz", sb.Index, c, got, want)
			}
		}
	}
}
