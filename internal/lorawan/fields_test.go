package lorawan

import (
	"encoding/hex"
	"testing"
)

func fieldMap(t *testing.T, phy string) (map[string]Field, []Field) {
	t.Helper()
	raw, err := hex.DecodeString(phy)
	if err != nil {
		t.Fatal(err)
	}
	fields := Fields(raw)
	m := make(map[string]Field)
	end := 0
	for _, f := range fields {
		m[f.Name] = f
		if f.Offset != end {
			t.Errorf("field %s starts at %d, previous field ended at %d", f.Name, f.Offset, end)
		}
		if f.Hex != phy[2*f.Offset:2*(f.Offset+f.Length)] {
			t.Errorf("field %s hex = %s, bytes at its offset are %s", f.Name, f.Hex, phy[2*f.Offset:2*(f.Offset+f.Length)])
		}
		end = f.Offset + f.Length
	}
	if end != len(raw) {
		t.Errorf("fields cover %d bytes of %d", end, len(raw))
	}
	return m, fields
}

// Packets and expected values are from the lora-packet README and tests.
func TestFieldsOfADataFrame(t *testing.T) {
	m, fields := fieldMap(t, "40f17dbe4900020001954378762b11ff0d")
	want := []struct{ name, hex, value string }{
		{"MHDR", "40", "Unconfirmed Data Up"},
		{"DevAddr", "f17dbe49", "49be7df1"},
		{"FCtrl", "00", "ADR=0 ADRACKReq=0 ACK=0 ClassB=0 FOptsLen=0"},
		{"FCnt", "0200", "2"},
		{"FPort", "01", "1"},
		{"FRMPayload", "95437876", "4 bytes, encrypted"},
		{"MIC", "2b11ff0d", ""},
	}
	if len(fields) != len(want) {
		t.Fatalf("got %d fields, want %d: %+v", len(fields), len(want), fields)
	}
	for i, w := range want {
		f := fields[i]
		if f.Name != w.name || f.Hex != w.hex || f.Value != w.value {
			t.Errorf("field %d = %s %s %q, want %s %s %q", i, f.Name, f.Hex, f.Value, w.name, w.hex, w.value)
		}
	}
	if m["DevAddr"].Offset != 1 || m["MIC"].Offset != 13 {
		t.Errorf("offsets: DevAddr %d, MIC %d", m["DevAddr"].Offset, m["MIC"].Offset)
	}
}

func TestFieldsOfAJoinRequest(t *testing.T) {
	m, fields := fieldMap(t, "0039363463336913aa05693574323831338ef1c1d5ec6c")
	if len(fields) != 5 {
		t.Fatalf("got %d fields, want 5: %+v", len(fields), fields)
	}
	if m["MHDR"].Value != "Join Request" {
		t.Errorf("MHDR value = %q", m["MHDR"].Value)
	}
	if m["JoinEUI"].Value != "aa13693363343639" || m["DevEUI"].Value != "3331383274356905" {
		t.Errorf("JoinEUI %s DevEUI %s", m["JoinEUI"].Value, m["DevEUI"].Value)
	}
	if m["DevNonce"].Value != "61838" || m["DevNonce"].Hex != "8ef1" {
		t.Errorf("DevNonce = %+v", m["DevNonce"])
	}
	if m["MIC"].Hex != "c1d5ec6c" {
		t.Errorf("MIC = %+v", m["MIC"])
	}
}

func TestFieldsOfAFrameWithFOptsAndNoPort(t *testing.T) {
	m, _ := fieldMap(t, "60da1b01268201000605cafef00d")
	if m["FOpts"].Hex != "0605" {
		t.Errorf("FOpts = %+v", m["FOpts"])
	}
	if m["FCtrl"].Value != "ADR=1 ACK=0 FPending=0 FOptsLen=2" {
		t.Errorf("FCtrl value = %q", m["FCtrl"].Value)
	}
	if _, ok := m["FPort"]; ok {
		t.Error("unexpected FPort")
	}
}

func TestFieldsOfAnUnknownFrameStillCoverEveryByte(t *testing.T) {
	for _, phy := range []string{"e0010203040506", "40", "4001", "20386337ccbbaae7cd2c010000d9d0a6e7", "00112233"} {
		fieldMap(t, phy)
	}
}

func TestFieldsOfAnEmptyPayloadIsAnEmptyList(t *testing.T) {
	if got := Fields(nil); got == nil || len(got) != 0 {
		t.Errorf("Fields(nil) = %#v, want an empty non-nil list", got)
	}
}
