package lorawan

import (
	"encoding/hex"
	"testing"
)

func TestParse_JoinRequest(t *testing.T) {
	// Real JoinRequest frame: MHDR=0x00, JoinEUI, DevEUI, DevNonce, MIC
	// MType = 0x00 (JoinRequest), Major = 0x00
	// MHDR(1) + JoinEUI(8) + DevEUI(8) + DevNonce(2) + MIC(4) = 23 bytes
	raw, _ := hex.DecodeString("0001020304050607080910111213141516171819202122")
	f, err := Parse(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if f.MType != MTypeJoinRequest {
		t.Errorf("expected MType JoinRequest, got %s", f.MType)
	}
	if !f.MType.IsJoin() {
		t.Error("JoinRequest should be a join message")
	}
	if !f.MType.IsUplink() {
		t.Error("JoinRequest should be uplink")
	}
	if f.JoinEUI == "" {
		t.Error("expected JoinEUI to be parsed")
	}
	if f.DevEUI == "" {
		t.Error("expected DevEUI to be parsed")
	}
}

func TestParse_UnconfirmedDataUp(t *testing.T) {
	// Construct a minimal unconfirmed data up frame:
	// MHDR: 0x40 (MType=010=UnconfirmedDataUp, Major=00)
	// DevAddr: 0x01020304 (little-endian in frame: 04 03 02 01)
	// FCtrl: 0x80 (ADR=1, FOptsLen=0)
	// FCnt: 0x0001 (little-endian: 01 00)
	// FPort: 0x01
	// FRMPayload: 0xAA 0xBB
	// MIC: 0xDE 0xAD 0xBE 0xEF
	raw, _ := hex.DecodeString("40" + "04030201" + "80" + "0100" + "01" + "AABB" + "DEADBEEF")
	f, err := Parse(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if f.MType != MTypeUnconfirmedDataUp {
		t.Errorf("expected UnconfirmedDataUp, got %s", f.MType)
	}
	if f.DevAddr != "01020304" {
		t.Errorf("expected DevAddr 01020304, got %s", f.DevAddr)
	}
	if !f.ADR {
		t.Error("expected ADR=true")
	}
	if f.FCnt != 1 {
		t.Errorf("expected FCnt 1, got %d", f.FCnt)
	}
	if f.FPort == nil || *f.FPort != 1 {
		t.Error("expected FPort=1")
	}
	if len(f.FRMPayload) != 2 {
		t.Errorf("expected FRMPayload len 2, got %d", len(f.FRMPayload))
	}
	if f.MIC != "deadbeef" {
		t.Errorf("expected MIC deadbeef, got %s", f.MIC)
	}
	if !f.MType.IsData() {
		t.Error("should be data frame")
	}
	if !f.MType.IsUplink() {
		t.Error("should be uplink")
	}
}

func TestParse_ConfirmedDataUp(t *testing.T) {
	// MHDR: 0x80 (MType=100=ConfirmedDataUp, Major=00)
	// DevAddr: 0xAABBCCDD (LE: DD CC BB AA)
	// FCtrl: 0x00 (no flags, FOptsLen=0)
	// FCnt: 0x0005 (LE: 05 00)
	// FPort: 0x02
	// MIC: 0x11223344
	raw, _ := hex.DecodeString("80" + "DDCCBBAA" + "00" + "0500" + "02" + "11223344")
	f, err := Parse(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if f.MType != MTypeConfirmedDataUp {
		t.Errorf("expected ConfirmedDataUp, got %s", f.MType)
	}
	if f.DevAddr != "aabbccdd" {
		t.Errorf("expected DevAddr aabbccdd, got %s", f.DevAddr)
	}
	if f.FCnt != 5 {
		t.Errorf("expected FCnt 5, got %d", f.FCnt)
	}
}

func TestParse_DataFrameWithFOpts(t *testing.T) {
	// MHDR: 0x40 (UnconfirmedDataUp)
	// DevAddr: 0x01020304 (LE: 04030201)
	// FCtrl: 0x02 (FOptsLen=2)
	// FCnt: 0x0001 (LE: 0100)
	// FOpts: 0xFF 0xFE (2 bytes)
	// No FPort, no FRMPayload
	// MIC: 0xDEADBEEF
	raw, _ := hex.DecodeString("40" + "04030201" + "02" + "0100" + "FFFE" + "DEADBEEF")
	f, err := Parse(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if f.FOptsLen != 2 {
		t.Errorf("expected FOptsLen 2, got %d", f.FOptsLen)
	}
	if len(f.FOpts) != 2 {
		t.Errorf("expected FOpts len 2, got %d", len(f.FOpts))
	}
	if f.FPort != nil {
		t.Error("expected no FPort when no payload after FOpts")
	}
}

func TestParse_TooShort(t *testing.T) {
	raw := []byte{0x40, 0x01, 0x02, 0x03}
	_, err := Parse(raw)
	if err == nil {
		t.Error("expected error for payload too short")
	}
}

func TestMType_String(t *testing.T) {
	tests := []struct {
		m    MType
		want string
	}{
		{MTypeJoinRequest, "JoinRequest"},
		{MTypeJoinAccept, "JoinAccept"},
		{MTypeUnconfirmedDataUp, "UnconfirmedDataUp"},
		{MTypeConfirmedDataDown, "ConfirmedDataDown"},
		{MTypeProprietary, "Proprietary"},
	}
	for _, tt := range tests {
		if got := tt.m.String(); got != tt.want {
			t.Errorf("MType(%d).String() = %s, want %s", tt.m, got, tt.want)
		}
	}
}

func TestParse_MinimalDataFrame(t *testing.T) {
	// Minimum data frame: MHDR(1) + DevAddr(4) + FCtrl(1) + FCnt(2) + MIC(4) = 12 bytes
	// No FPort, no FRMPayload, no FOpts
	raw, _ := hex.DecodeString("40" + "04030201" + "00" + "0100" + "DEADBEEF")
	f, err := Parse(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if f.MType != MTypeUnconfirmedDataUp {
		t.Errorf("expected UnconfirmedDataUp, got %s", f.MType)
	}
	if f.FPort != nil {
		t.Error("expected no FPort for minimal frame")
	}
	if f.FRMPayload != nil {
		t.Error("expected no FRMPayload for minimal frame")
	}
}
