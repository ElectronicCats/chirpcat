// Package lorawan provides LoRaWAN protocol parsing and regional frequency plans.
package lorawan

// US915 frequency plan constants per LoRaWAN Regional Parameters v1.0.3.
// 64 uplink channels (125kHz) + 8 uplink channels (500kHz) + 8 downlink channels (500kHz).

// US915Channel defines a single LoRaWAN channel.
type US915Channel struct {
	Index       int    // Channel number (0-71 uplink, 0-7 downlink)
	FrequencyHz uint32 // Center frequency in Hz
	BandwidthHz uint32 // Bandwidth in Hz
	MinDR       int    // Minimum data rate index
	MaxDR       int    // Maximum data rate index
}

// US915SubBand defines a sub-band with its channels and RF chain tuning.
type US915SubBand struct {
	Index    int    // Sub-band number (1-8)
	Name     string // Human-readable name
	MinHz    uint32 // Lowest channel center frequency
	MaxHz    uint32 // Highest channel center frequency

	// 8 x 125kHz channel indices (from the 64-channel plan)
	Channels125k [8]int

	// 1 x 500kHz channel index (from the 8-channel plan, indices 64-71)
	Channel500k int

	// RF chain center frequencies for the SX1302/SX1303 concentrator.
	// RF0 covers the lower 4 channels, RF1 covers the upper 4 channels.
	// IF channels are offset from these centers.
	RF0CenterHz uint32
	RF1CenterHz uint32
}

// US915UplinkChannels125k defines all 64 x 125kHz uplink channels.
// Channel i: 902.3 + i*0.2 MHz, i = 0..63
func US915UplinkChannels125k() [64]US915Channel {
	var channels [64]US915Channel
	for i := 0; i < 64; i++ {
		channels[i] = US915Channel{
			Index:       i,
			FrequencyHz: 902300000 + uint32(i)*200000,
			BandwidthHz: 125000,
			MinDR:       0, // DR0 = SF10BW125
			MaxDR:       3, // DR3 = SF7BW125
		}
	}
	return channels
}

// US915UplinkChannels500k defines all 8 x 500kHz uplink channels.
// Channel 64+i: 903.0 + i*1.6 MHz, i = 0..7
func US915UplinkChannels500k() [8]US915Channel {
	var channels [8]US915Channel
	for i := 0; i < 8; i++ {
		channels[i] = US915Channel{
			Index:       64 + i,
			FrequencyHz: 903000000 + uint32(i)*1600000,
			BandwidthHz: 500000,
			MinDR:       4, // DR4 = SF8BW500
			MaxDR:       4,
		}
	}
	return channels
}

// US915DownlinkChannels defines the 8 downlink channels.
// Channel i: 923.3 + i*0.6 MHz, i = 0..7
func US915DownlinkChannels() [8]US915Channel {
	var channels [8]US915Channel
	for i := 0; i < 8; i++ {
		channels[i] = US915Channel{
			Index:       i,
			FrequencyHz: 923300000 + uint32(i)*600000,
			BandwidthHz: 500000,
			MinDR:       8,  // DR8 = SF12BW500
			MaxDR:       13, // DR13 = SF7BW500
		}
	}
	return channels
}

// US915SubBands returns all 8 US915 sub-band definitions with RF chain tuning.
//
// Each sub-band has 8 x 125kHz channels spaced 200kHz apart (1.4MHz total span)
// plus 1 x 500kHz channel. The SX1302/SX1303 has 2 RF chains; we split
// 4 channels per RF chain, centering each RF chain on its group.
//
// Sub-band N (1-indexed): 125kHz channels (N-1)*8 .. (N-1)*8+7
//
//	RF0 center = midpoint of channels 0-3 of the sub-band
//	RF1 center = midpoint of channels 4-7 of the sub-band
func US915SubBands() [8]US915SubBand {
	ch125 := US915UplinkChannels125k()

	var subbands [8]US915SubBand
	for sb := 0; sb < 8; sb++ {
		baseIdx := sb * 8

		var ch125Indices [8]int
		for i := 0; i < 8; i++ {
			ch125Indices[i] = baseIdx + i
		}

		// RF0 covers channels 0-3: center = average of ch0 and ch3 frequencies
		// Channels are 200kHz apart, so 4 channels span 600kHz
		// Center of channels 0-3 = ch0_freq + 300kHz
		rf0Center := ch125[baseIdx].FrequencyHz + 300000

		// RF1 covers channels 4-7: center = average of ch4 and ch7 frequencies
		rf1Center := ch125[baseIdx+4].FrequencyHz + 300000

		subbands[sb] = US915SubBand{
			Index:        sb + 1,
			Name:         subBandName(sb + 1),
			MinHz:        ch125[baseIdx].FrequencyHz,
			MaxHz:        ch125[baseIdx+7].FrequencyHz,
			Channels125k: ch125Indices,
			Channel500k:  64 + sb,
			RF0CenterHz:  rf0Center,
			RF1CenterHz:  rf1Center,
		}
	}
	return subbands
}

// US915IFOffsets returns the IF channel frequency offsets relative to their
// RF chain center for a standard 8-channel sub-band configuration.
// Channels 0-3 are on RF0, channels 4-7 are on RF1.
// Each pair of adjacent channels is 200kHz apart.
func US915IFOffsets() [8]int32 {
	// For RF0 (channels 0-3 of sub-band), center is at ch0+300kHz:
	//   ch0: -300kHz, ch1: -100kHz, ch2: +100kHz, ch3: +300kHz
	// For RF1 (channels 4-7 of sub-band), center is at ch4+300kHz:
	//   ch4: -300kHz, ch5: -100kHz, ch6: +100kHz, ch7: +300kHz
	return [8]int32{
		-300000, // IF0 on RF0
		-100000, // IF1 on RF0
		100000,  // IF2 on RF0
		300000,  // IF3 on RF0
		-300000, // IF4 on RF1
		-100000, // IF5 on RF1
		100000,  // IF6 on RF1
		300000,  // IF7 on RF1
	}
}

// US915LoRaStdIFOffset returns the IF offset, relative to the RF chain 0
// centre, of the 500 kHz uplink channel of a sub-band (channels 64-71, used
// for DR4). RF chain 0 is centred 300 kHz above the first 125 kHz channel of
// the sub-band and the 500 kHz channel is 700 kHz above it.
func US915LoRaStdIFOffset() int32 {
	return 400000
}

// US915IFRFChain returns which RF chain (0 or 1) each IF channel uses.
func US915IFRFChain() [8]uint8 {
	return [8]uint8{0, 0, 0, 0, 1, 1, 1, 1}
}

func subBandName(n int) string {
	switch n {
	case 1:
		return "SB1 (902.3-903.7 MHz)"
	case 2:
		return "SB2 (903.9-905.3 MHz)"
	case 3:
		return "SB3 (905.5-906.9 MHz)"
	case 4:
		return "SB4 (907.1-908.5 MHz)"
	case 5:
		return "SB5 (908.7-910.1 MHz)"
	case 6:
		return "SB6 (910.3-911.7 MHz)"
	case 7:
		return "SB7 (911.9-913.3 MHz)"
	case 8:
		return "SB8 (913.5-914.9 MHz)"
	default:
		return "Unknown"
	}
}
