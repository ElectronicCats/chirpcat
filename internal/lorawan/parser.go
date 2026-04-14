// Package lorawan provides LoRaWAN MAC layer parsing for raw PHY payloads.
package lorawan

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
)

// MType represents the LoRaWAN message type (MHDR bits 7..5).
type MType uint8

const (
	MTypeJoinRequest         MType = 0x00
	MTypeJoinAccept          MType = 0x01
	MTypeUnconfirmedDataUp   MType = 0x02
	MTypeUnconfirmedDataDown MType = 0x03
	MTypeConfirmedDataUp     MType = 0x04
	MTypeConfirmedDataDown   MType = 0x05
	MTypeRejoinRequest       MType = 0x06
	MTypeProprietary         MType = 0x07
)

// String returns the human-readable MType name.
func (m MType) String() string {
	switch m {
	case MTypeJoinRequest:
		return "JoinRequest"
	case MTypeJoinAccept:
		return "JoinAccept"
	case MTypeUnconfirmedDataUp:
		return "UnconfirmedDataUp"
	case MTypeUnconfirmedDataDown:
		return "UnconfirmedDataDown"
	case MTypeConfirmedDataUp:
		return "ConfirmedDataUp"
	case MTypeConfirmedDataDown:
		return "ConfirmedDataDown"
	case MTypeRejoinRequest:
		return "RejoinRequest"
	case MTypeProprietary:
		return "Proprietary"
	default:
		return fmt.Sprintf("Unknown(0x%02x)", uint8(m))
	}
}

// IsUplink returns true if this is an uplink message type.
func (m MType) IsUplink() bool {
	return m == MTypeJoinRequest || m == MTypeUnconfirmedDataUp ||
		m == MTypeConfirmedDataUp || m == MTypeRejoinRequest
}

// IsJoin returns true if this is a join-related message.
func (m MType) IsJoin() bool {
	return m == MTypeJoinRequest || m == MTypeJoinAccept || m == MTypeRejoinRequest
}

// IsData returns true if this is a data frame (confirmed or unconfirmed).
func (m MType) IsData() bool {
	return m == MTypeUnconfirmedDataUp || m == MTypeUnconfirmedDataDown ||
		m == MTypeConfirmedDataUp || m == MTypeConfirmedDataDown
}

// Major represents the LoRaWAN major version (MHDR bits 1..0).
type Major uint8

const (
	MajorLoRaWANR1 Major = 0x00
)

// Frame represents a parsed LoRaWAN PHY payload.
type Frame struct {
	// MHDR fields
	MType MType `json:"mtype"`
	Major Major `json:"major"`

	// For data frames (MType 0x02..0x05)
	DevAddr    string `json:"dev_addr,omitempty"`
	FCtrl      uint8  `json:"fctrl,omitempty"`
	FCnt       uint16 `json:"fcnt,omitempty"`
	FOpts      []byte `json:"fopts,omitempty"`
	FPort      *uint8 `json:"fport,omitempty"`
	FRMPayload []byte `json:"frm_payload,omitempty"`

	// FCtrl decoded fields
	ADR       bool `json:"adr,omitempty"`
	ADRAckReq bool `json:"adr_ack_req,omitempty"`
	ACK       bool `json:"ack,omitempty"`
	FPending  bool `json:"fpending,omitempty"`  // downlink only
	ClassB    bool `json:"class_b,omitempty"`   // uplink only
	FOptsLen  uint8 `json:"fopts_len,omitempty"`

	// For JoinRequest (MType 0x00)
	JoinEUI  string `json:"join_eui,omitempty"`
	DevEUI   string `json:"dev_eui,omitempty"`
	DevNonce uint16 `json:"dev_nonce,omitempty"`

	// MIC (last 4 bytes of every frame)
	MIC string `json:"mic"`

	// Raw bytes for reference
	RawMHDR byte `json:"raw_mhdr"`
}

// Parse decodes a raw LoRaWAN PHY payload into a Frame.
// The input is the raw bytes after LoRa demodulation (the PHYPayload).
func Parse(payload []byte) (*Frame, error) {
	if len(payload) < 5 {
		return nil, fmt.Errorf("payload too short: %d bytes (minimum 5)", len(payload))
	}

	f := &Frame{
		RawMHDR: payload[0],
		MType:   MType((payload[0] >> 5) & 0x07),
		Major:   Major(payload[0] & 0x03),
		MIC:     hex.EncodeToString(payload[len(payload)-4:]),
	}

	switch {
	case f.MType == MTypeJoinRequest:
		return parseJoinRequest(f, payload)
	case f.MType == MTypeJoinAccept:
		return parseJoinAccept(f, payload)
	case f.MType.IsData():
		return parseDataFrame(f, payload)
	case f.MType == MTypeRejoinRequest:
		return parseRejoinRequest(f, payload)
	default:
		// Proprietary or unknown -- return what we have
		return f, nil
	}
}

// parseJoinRequest parses a JoinRequest frame.
// JoinRequest: MHDR(1) | JoinEUI(8) | DevEUI(8) | DevNonce(2) | MIC(4) = 23 bytes
func parseJoinRequest(f *Frame, payload []byte) (*Frame, error) {
	if len(payload) != 23 {
		return f, fmt.Errorf("JoinRequest expected 23 bytes, got %d", len(payload))
	}

	// JoinEUI and DevEUI are little-endian in the frame
	joinEUI := make([]byte, 8)
	for i := 0; i < 8; i++ {
		joinEUI[7-i] = payload[1+i]
	}
	f.JoinEUI = hex.EncodeToString(joinEUI)

	devEUI := make([]byte, 8)
	for i := 0; i < 8; i++ {
		devEUI[7-i] = payload[9+i]
	}
	f.DevEUI = hex.EncodeToString(devEUI)

	f.DevNonce = binary.LittleEndian.Uint16(payload[17:19])

	return f, nil
}

// parseJoinAccept parses a JoinAccept frame.
// JoinAccept is encrypted, so we can only identify the MType and MIC.
// JoinAccept: MHDR(1) | Encrypted(12 or 28) | MIC(4) = 17 or 33 bytes
func parseJoinAccept(f *Frame, payload []byte) (*Frame, error) {
	if len(payload) != 17 && len(payload) != 33 {
		return f, fmt.Errorf("JoinAccept expected 17 or 33 bytes, got %d", len(payload))
	}
	// JoinAccept payload is encrypted; we can't decode further without the key
	return f, nil
}

// parseDataFrame parses a data frame (unconfirmed/confirmed up/down).
// Data: MHDR(1) | DevAddr(4) | FCtrl(1) | FCnt(2) | FOpts(0..15) | [FPort(1) | FRMPayload(N)] | MIC(4)
func parseDataFrame(f *Frame, payload []byte) (*Frame, error) {
	// Minimum: MHDR(1) + DevAddr(4) + FCtrl(1) + FCnt(2) + MIC(4) = 12
	if len(payload) < 12 {
		return f, fmt.Errorf("data frame too short: %d bytes (minimum 12)", len(payload))
	}

	// DevAddr is little-endian
	devAddr := make([]byte, 4)
	devAddr[0] = payload[4]
	devAddr[1] = payload[3]
	devAddr[2] = payload[2]
	devAddr[3] = payload[1]
	f.DevAddr = hex.EncodeToString(devAddr)

	// FCtrl
	fctrl := payload[5]
	f.FCtrl = fctrl
	f.ADR = (fctrl & 0x80) != 0
	f.FOptsLen = fctrl & 0x0F

	if f.MType.IsUplink() {
		f.ADRAckReq = (fctrl & 0x40) != 0
		f.ACK = (fctrl & 0x20) != 0
		f.ClassB = (fctrl & 0x10) != 0
	} else {
		f.ACK = (fctrl & 0x20) != 0
		f.FPending = (fctrl & 0x10) != 0
	}

	// FCnt (16-bit in the frame, full 32-bit needs context)
	f.FCnt = binary.LittleEndian.Uint16(payload[6:8])

	// FOpts
	fhdrLen := 8 + int(f.FOptsLen) // MHDR(1) + DevAddr(4) + FCtrl(1) + FCnt(2) + FOpts(N)
	if fhdrLen+4 > len(payload) {
		return f, fmt.Errorf("FOptsLen %d exceeds payload length", f.FOptsLen)
	}

	if f.FOptsLen > 0 {
		f.FOpts = make([]byte, f.FOptsLen)
		copy(f.FOpts, payload[8:8+f.FOptsLen])
	}

	// FPort + FRMPayload (optional, present if there are bytes between FHDR and MIC)
	macPayload := payload[fhdrLen : len(payload)-4]
	if len(macPayload) > 0 {
		fport := macPayload[0]
		f.FPort = &fport
		if len(macPayload) > 1 {
			f.FRMPayload = make([]byte, len(macPayload)-1)
			copy(f.FRMPayload, macPayload[1:])
		}
	}

	return f, nil
}

// parseRejoinRequest parses a RejoinRequest frame.
// RejoinRequest Type 0/2: MHDR(1) | RejoinType(1) | NetID(3) | DevEUI(8) | RJcount0(2) | MIC(4) = 19
// RejoinRequest Type 1: MHDR(1) | RejoinType(1) | JoinEUI(8) | DevEUI(8) | RJcount1(2) | MIC(4) = 24
func parseRejoinRequest(f *Frame, payload []byte) (*Frame, error) {
	if len(payload) < 19 {
		return f, fmt.Errorf("RejoinRequest too short: %d bytes", len(payload))
	}

	rejoinType := payload[1]
	if rejoinType == 1 && len(payload) >= 24 {
		joinEUI := make([]byte, 8)
		for i := 0; i < 8; i++ {
			joinEUI[7-i] = payload[2+i]
		}
		f.JoinEUI = hex.EncodeToString(joinEUI)

		devEUI := make([]byte, 8)
		for i := 0; i < 8; i++ {
			devEUI[7-i] = payload[10+i]
		}
		f.DevEUI = hex.EncodeToString(devEUI)
	} else if len(payload) >= 19 {
		// Type 0 or 2: NetID(3) + DevEUI(8)
		devEUI := make([]byte, 8)
		for i := 0; i < 8; i++ {
			devEUI[7-i] = payload[5+i]
		}
		f.DevEUI = hex.EncodeToString(devEUI)
	}

	return f, nil
}
