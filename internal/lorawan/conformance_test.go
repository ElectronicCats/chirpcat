package lorawan

import (
	"encoding/hex"
	"strings"
	"testing"
)

func TestHeaderProblems(t *testing.T) {
	join := "0039363463336913aa05693574323831338ef1c1d5ec6c" // lora-packet example
	data := "40da1b0126000100" + "01aabb" + "01020304"
	cases := []struct {
		name, hex string
		want      string // substring of one problem; "" means none
	}{
		{"valid join-request", join, ""},
		{"valid data uplink", data, ""},
		{"valid data uplink without port and payload", "40da1b0126000100" + "01020304", ""},
		{"text TX...", hex.EncodeToString([]byte("TX 40DEADBEEF0000")), "RFU bits"},
		{"text hola", hex.EncodeToString([]byte("hola")), "RFU bits"},
		{"major version 3", "43da1b012600010001aabb01020304", "Major"},
		{"proprietary message", "e04802000044fa00ff8bf84c67", "proprietary"},
		{"join-request one byte short", join[:len(join)-2], "23 bytes"},
		{"data frame shorter than its header and MIC", "40da1b01260001" + "010203", "12 bytes"},
		{"FOpts longer than the frame", "40da1b0126" + "0f" + "0100" + "01020304", "FOpts"},
		{"empty", "", "empty"},
	}
	for _, c := range cases {
		raw, err := hex.DecodeString(c.hex)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		got := strings.Join(HeaderProblems(raw), "; ")
		if c.want == "" && got != "" {
			t.Errorf("%s: unexpected problems: %s", c.name, got)
		}
		if c.want != "" && !strings.Contains(got, c.want) {
			t.Errorf("%s: problems %q, want one mentioning %q", c.name, got, c.want)
		}
	}
}
