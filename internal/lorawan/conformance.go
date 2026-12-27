package lorawan

// HeaderProblems lists the reasons why a payload cannot be a LoRaWAN R1
// message, judged only by what a receiver without keys can check: the MHDR
// bits and the frame length. An empty result means the frame is plausible,
// not that it is genuine: only the MIC, which needs the device keys, proves
// that.
func HeaderProblems(payload []byte) []string {
	if len(payload) == 0 {
		return []string{"empty payload"}
	}
	var out []string
	mhdr := payload[0]
	if mhdr&0x1c != 0 {
		out = append(out, "MHDR RFU bits are not zero (LoRaWAN 1.0.2 4.2)")
	}
	if mhdr&0x03 != 0 {
		out = append(out, "Major version is not LoRaWAN R1 (LoRaWAN 1.0.2 4.2.2)")
	}
	switch mtype := MType(mhdr >> 5); {
	case mtype == MTypeProprietary:
		out = append(out, "MType 111 is a proprietary message (LoRaWAN 1.0.2 4.2.1)")
	case mtype == MTypeJoinRequest:
		if len(payload) != 23 {
			out = append(out, "Join-Request is not 23 bytes long (LoRaWAN 1.0.2 6.2.4)")
		}
	case mtype.IsData():
		// MHDR 1 + DevAddr 4 + FCtrl 1 + FCnt 2 + MIC 4.
		if len(payload) < 12 {
			out = append(out, "data frame is shorter than 12 bytes, its header plus MIC (LoRaWAN 1.0.2 4.3.1)")
		} else if 12+int(payload[5]&0x0f) > len(payload) {
			out = append(out, "FOpts is longer than the frame (LoRaWAN 1.0.2 4.3.1)")
		}
	}
	return out
}
