package lorawan

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
)

// referenceVector is one packet decoded by the lora-packet library
// (github.com/anthonykirby/lora-packet, version 0.9.4). The file
// testdata/lora_packet_vectors.json holds that library's own example packets
// plus packets built with its encoder; the expected values are its output,
// not values derived from this parser.
type referenceVector struct {
	PHY        string `json:"phy"`
	MType      string `json:"mtype"`
	DevAddr    string `json:"dev_addr"`
	FCtrl      uint8  `json:"fctrl"`
	FCnt       uint16 `json:"fcnt"`
	FOpts      string `json:"fopts"`
	FPort      *uint8 `json:"fport"`
	FRMPayload string `json:"frm_payload"`
	ADR        bool   `json:"adr"`
	ADRAckReq  bool   `json:"adr_ack_req"`
	ACK        bool   `json:"ack"`
	FPending   bool   `json:"fpending"`
	JoinEUI    string `json:"join_eui"`
	DevEUI     string `json:"dev_eui"`
	DevNonce   uint16 `json:"dev_nonce"`
	MIC        string `json:"mic"`
}

// referenceMTypeNames maps lora-packet's message type names to this package's.
var referenceMTypeNames = map[string]MType{
	"Join Request":          MTypeJoinRequest,
	"Join Accept":           MTypeJoinAccept,
	"Unconfirmed Data Up":   MTypeUnconfirmedDataUp,
	"Unconfirmed Data Down": MTypeUnconfirmedDataDown,
	"Confirmed Data Up":     MTypeConfirmedDataUp,
	"Confirmed Data Down":   MTypeConfirmedDataDown,
	"Rejoin Request":        MTypeRejoinRequest,
	"Proprietary":           MTypeProprietary,
}

func TestParseMatchesLoraPacketReference(t *testing.T) {
	raw, err := os.ReadFile("testdata/lora_packet_vectors.json")
	if err != nil {
		t.Fatalf("read vectors: %v", err)
	}
	var vectors []referenceVector
	if err := json.Unmarshal(raw, &vectors); err != nil {
		t.Fatalf("decode vectors: %v", err)
	}
	if len(vectors) < 10 {
		t.Fatalf("expected at least 10 reference vectors, got %d", len(vectors))
	}

	for _, v := range vectors {
		t.Run(v.PHY, func(t *testing.T) {
			phy, err := hex.DecodeString(v.PHY)
			if err != nil {
				t.Fatalf("bad vector hex: %v", err)
			}
			f, err := Parse(phy)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			want, ok := referenceMTypeNames[v.MType]
			if !ok {
				t.Fatalf("unknown reference mtype %q", v.MType)
			}
			if f.MType != want {
				t.Errorf("MType = %s, reference %s", f.MType, v.MType)
			}
			if f.MIC != v.MIC {
				t.Errorf("MIC = %s, reference %s", f.MIC, v.MIC)
			}
			if f.DevAddr != v.DevAddr {
				t.Errorf("DevAddr = %s, reference %s", f.DevAddr, v.DevAddr)
			}
			if f.JoinEUI != v.JoinEUI {
				t.Errorf("JoinEUI = %s, reference %s", f.JoinEUI, v.JoinEUI)
			}
			if f.DevEUI != v.DevEUI {
				t.Errorf("DevEUI = %s, reference %s", f.DevEUI, v.DevEUI)
			}
			if f.DevNonce != v.DevNonce {
				t.Errorf("DevNonce = %d, reference %d", f.DevNonce, v.DevNonce)
			}
			if f.FCtrl != v.FCtrl {
				t.Errorf("FCtrl = %#x, reference %#x", f.FCtrl, v.FCtrl)
			}
			if f.FCnt != v.FCnt {
				t.Errorf("FCnt = %d, reference %d", f.FCnt, v.FCnt)
			}
			if got := hex.EncodeToString(f.FOpts); got != v.FOpts {
				t.Errorf("FOpts = %s, reference %s", got, v.FOpts)
			}
			if got := hex.EncodeToString(f.FRMPayload); got != v.FRMPayload {
				t.Errorf("FRMPayload = %s, reference %s", got, v.FRMPayload)
			}
			switch {
			case v.FPort == nil && f.FPort != nil:
				t.Errorf("FPort = %d, reference has none", *f.FPort)
			case v.FPort != nil && f.FPort == nil:
				t.Errorf("FPort missing, reference %d", *v.FPort)
			case v.FPort != nil && *f.FPort != *v.FPort:
				t.Errorf("FPort = %d, reference %d", *f.FPort, *v.FPort)
			}
			if f.ADR != v.ADR {
				t.Errorf("ADR = %v, reference %v", f.ADR, v.ADR)
			}
			if f.ACK != v.ACK {
				t.Errorf("ACK = %v, reference %v", f.ACK, v.ACK)
			}
			if f.ADRAckReq != v.ADRAckReq {
				t.Errorf("ADRAckReq = %v, reference %v", f.ADRAckReq, v.ADRAckReq)
			}
			if f.FPending != v.FPending {
				t.Errorf("FPending = %v, reference %v", f.FPending, v.FPending)
			}
		})
	}
}
