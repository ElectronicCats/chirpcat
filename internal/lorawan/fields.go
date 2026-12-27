package lorawan

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
)

// Field is one named slice of a PHY payload, for showing a frame byte by byte.
type Field struct {
	Name   string `json:"name"`
	Offset int    `json:"offset"`
	Length int    `json:"length"`
	Hex    string `json:"hex"`   // bytes as sent on air
	Value  string `json:"value"` // decoded meaning, empty when there is none
}

// mtypeDisplayNames follow the naming of the LoRaWAN specification.
var mtypeDisplayNames = map[MType]string{
	MTypeJoinRequest:         "Join Request",
	MTypeJoinAccept:          "Join Accept",
	MTypeUnconfirmedDataUp:   "Unconfirmed Data Up",
	MTypeUnconfirmedDataDown: "Unconfirmed Data Down",
	MTypeConfirmedDataUp:     "Confirmed Data Up",
	MTypeConfirmedDataDown:   "Confirmed Data Down",
	MTypeRejoinRequest:       "Rejoin Request",
	MTypeProprietary:         "Proprietary",
}

// Fields splits a PHY payload into its LoRaWAN fields. The fields are
// contiguous and cover every byte: anything that cannot be interpreted is
// returned as a "Payload" field.
func Fields(payload []byte) []Field {
	out := []Field{}
	if len(payload) == 0 {
		return out
	}
	pos := 0
	add := func(name string, length int, value string) {
		out = append(out, Field{
			Name: name, Offset: pos, Length: length,
			Hex: hex.EncodeToString(payload[pos : pos+length]), Value: value,
		})
		pos += length
	}
	rest := func(name, value string) {
		if pos < len(payload) {
			add(name, len(payload)-pos, value)
		}
	}
	reversed := func(length int) string {
		b := make([]byte, length)
		for i := 0; i < length; i++ {
			b[length-1-i] = payload[pos+i]
		}
		return hex.EncodeToString(b)
	}
	bit := func(v byte, mask byte) int {
		if v&mask != 0 {
			return 1
		}
		return 0
	}

	mtype := MType((payload[0] >> 5) & 0x07)
	add("MHDR", 1, mtypeDisplayNames[mtype])

	switch {
	case mtype == MTypeJoinRequest && len(payload) == 23:
		add("JoinEUI", 8, reversed(8))
		add("DevEUI", 8, reversed(8))
		add("DevNonce", 2, fmt.Sprint(binary.LittleEndian.Uint16(payload[pos:])))
		add("MIC", 4, "")

	case mtype == MTypeJoinAccept && (len(payload) == 17 || len(payload) == 33):
		add("Encrypted", len(payload)-5, "Join-Accept body, needs the AppKey")
		add("MIC", 4, "encrypted with the body")

	case mtype.IsData() && len(payload) >= 12:
		add("DevAddr", 4, reversed(4))
		fctrl := payload[pos]
		foptsLen := int(fctrl & 0x0f)
		if mtype.IsUplink() {
			add("FCtrl", 1, fmt.Sprintf("ADR=%d ADRACKReq=%d ACK=%d ClassB=%d FOptsLen=%d",
				bit(fctrl, 0x80), bit(fctrl, 0x40), bit(fctrl, 0x20), bit(fctrl, 0x10), foptsLen))
		} else {
			add("FCtrl", 1, fmt.Sprintf("ADR=%d ACK=%d FPending=%d FOptsLen=%d",
				bit(fctrl, 0x80), bit(fctrl, 0x20), bit(fctrl, 0x10), foptsLen))
		}
		add("FCnt", 2, fmt.Sprint(binary.LittleEndian.Uint16(payload[pos:])))
		if pos+foptsLen+4 > len(payload) {
			rest("Payload", "FOptsLen is longer than the frame")
			break
		}
		if foptsLen > 0 {
			add("FOpts", foptsLen, "MAC commands")
		}
		if body := len(payload) - 4 - pos; body > 0 {
			port := payload[pos]
			add("FPort", 1, fmt.Sprint(port))
			if body > 1 {
				what := "encrypted"
				if port == 0 {
					what = "encrypted MAC commands"
				}
				add("FRMPayload", body-1, fmt.Sprintf("%d bytes, %s", body-1, what))
			}
		}
		add("MIC", 4, "")

	default:
		rest("Payload", "")
	}
	return out
}
