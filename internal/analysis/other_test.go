package analysis

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func onlyGroup(t *testing.T, a *Analyzer) OtherDetail {
	t.Helper()
	groups := a.OtherGroups()
	if len(groups) != 1 {
		t.Fatalf("other traffic groups = %d, want 1: %+v", len(groups), groups)
	}
	d, ok := a.OtherGroup(groups[0].ID)
	if !ok {
		t.Fatalf("group %s not found by id", groups[0].ID)
	}
	return d
}

func TestTextSentOverLoRaIsNotADevice(t *testing.T) {
	// "T" is 0x54: read as a LoRaWAN header that is an unconfirmed data
	// uplink with RFU bits set, and "X 40" would be the DevAddr.
	a := New()
	a.Observe(pkt(t0, 8, 7, []byte("TX 40DEADBEEF000000010001014865\n")))

	if n := len(a.Devices()); n != 0 {
		t.Errorf("devices = %d, want 0", n)
	}
	g := onlyGroup(t, a)
	if g.Kind != OtherText || g.Packets != 1 {
		t.Errorf("kind = %q, packets = %d, want %q and 1", g.Kind, g.Packets, OtherText)
	}
	if len(g.Texts) != 1 || g.Texts[0] != `TX 40DEADBEEF000000010001014865\n` {
		t.Errorf("texts = %q", g.Texts)
	}
	if len(g.Reasons) == 0 || !strings.Contains(strings.Join(g.Reasons, "; "), "RFU bits") {
		t.Errorf("reasons = %q, want the RFU bits named", g.Reasons)
	}
	if a.Overview().NotLoRaWAN != 1 {
		t.Errorf("overview not_lorawan = %d, want 1", a.Overview().NotLoRaWAN)
	}
}

func TestLoRaWANFramesAreNotOtherTraffic(t *testing.T) {
	a := New()
	a.Observe(pkt(t0, 8, 10, joinRequest(euiA, 1)))
	a.Observe(pkt(t0, 9, 7, dataUp("26011bda", 1, 4)))
	if n := len(a.OtherGroups()); n != 0 {
		t.Errorf("other traffic groups = %d, want 0", n)
	}
	if n := len(a.Devices()); n != 2 {
		t.Errorf("devices = %d, want 2", n)
	}
}

func TestOtherTrafficIsGroupedByContentAndModulation(t *testing.T) {
	a := New()
	for i := 0; i < 3; i++ {
		a.Observe(pkt(t0.Add(time.Duration(i)*time.Minute), 8, 7, []byte("hola")))
	}
	a.Observe(pkt(t0, 8, 9, []byte("hola")))          // other spreading factor
	a.Observe(pkt(t0, 8, 7, []byte("TX 40DEADBEEF"))) // other text
	for i := 0; i < 2; i++ {
		e := pkt(t0, 8, 10, []byte{0xe0, 0x48, 0x02, 0x00, 0x00, byte(i), 0xfa})
		e.CodingRate = "4/7"
		a.Observe(e)
	}
	got := map[string]int{}
	for _, g := range a.OtherGroups() {
		got[fmt.Sprintf("%s|%s|SF%d|%s", g.Kind, g.Label, g.SF, g.CodingRate)] = g.Packets
	}
	want := map[string]int{
		`text|text "hola"|SF7|4/5`:           3,
		`text|text "hola"|SF9|4/5`:           1,
		`text|text "TX"|SF7|4/5`:             1,
		`binary|binary starting e0|SF10|4/7`: 2,
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("groups = %v\nwant     %v", got, want)
	}
}

func TestProprietaryMessageTypeIsItsOwnKind(t *testing.T) {
	a := New()
	a.Observe(pkt(t0, 8, 9, []byte{0xe0, 0x1e, 0xc5, 0x60, 0x12, 0x74, 0x05, 0x68}))
	if g := onlyGroup(t, a); g.Kind != OtherProprietary {
		t.Errorf("kind = %q, want %q", g.Kind, OtherProprietary)
	}
}

func TestPrintableTextThatStartsLikeADataFrameIsNotADevice(t *testing.T) {
	// "@" is 0x40, a valid unconfirmed data uplink header. An encrypted
	// LoRaWAN frame of this length that is all printable text is about a
	// one in a billion event.
	a := New()
	a.Observe(pkt(t0, 8, 7, []byte("@home sensor says 21.5 C")))
	if n := len(a.Devices()); n != 0 {
		t.Errorf("devices = %d, want 0", n)
	}
	if g := onlyGroup(t, a); g.Kind != OtherText {
		t.Errorf("kind = %q, want %q", g.Kind, OtherText)
	}
}

func TestStructureShowsWhichBytesStayAndWhichChange(t *testing.T) {
	a := New()
	for i := 0; i < 4; i++ {
		e := pkt(t0.Add(time.Duration(i)*time.Minute), 8, 10, []byte{0xe0, 0x48, 0x02, byte(i), 0xfa, byte(7 * i), 0xff})
		e.CodingRate = "4/7"
		a.Observe(e)
	}
	e := pkt(t0, 8, 10, []byte{0xe0, 0x01, 0x02})
	e.CodingRate = "4/7"
	a.Observe(e)

	g := onlyGroup(t, a)
	if len(g.Structure) != 2 {
		t.Fatalf("structure = %+v, want one entry per length", g.Structure)
	}
	if s := g.Structure[0]; s.Length != 7 || s.Packets != 4 || s.Mask != "e0 48 02 ?? fa ?? ff" {
		t.Errorf("most common length: %+v, want length 7, 4 packets, mask e0 48 02 ?? fa ?? ff", s)
	}
	if s := g.Structure[1]; s.Length != 3 || s.Packets != 1 || s.Mask != "e0 01 02" {
		t.Errorf("second length: %+v", s)
	}
}

func TestRepeatsAndIntervalAreMeasured(t *testing.T) {
	a := New()
	for i := 0; i < 5; i++ {
		a.Observe(pkt(t0.Add(time.Duration(i)*90*time.Second), 8+i%2, 7, []byte("hola")))
	}
	g := onlyGroup(t, a)
	if g.Packets != 5 || g.DistinctPayloads != 1 {
		t.Errorf("packets = %d, distinct = %d, want 5 and 1", g.Packets, g.DistinctPayloads)
	}
	if g.MedianGapS != 90 {
		t.Errorf("median gap = %v s, want 90", g.MedianGapS)
	}
	if g.ChannelsUsed != 2 || len(g.Recent) != 5 {
		t.Errorf("channels = %d, recent = %d, want 2 and 5", g.ChannelsUsed, len(g.Recent))
	}
}

func TestByteEntropyNeedsEnoughDataAndSeparatesRandomFromConstant(t *testing.T) {
	few := New()
	few.Observe(pkt(t0, 8, 10, []byte{0xe0, 1, 2, 3}))
	if g := onlyGroup(t, few); g.EntropyBits != nil {
		t.Errorf("entropy from 4 bytes = %v, want none", *g.EntropyBits)
	}

	constant, spread := New(), New()
	for i := 0; i < 8; i++ {
		c := make([]byte, 64)
		s := make([]byte, 64)
		for j := range c {
			c[j] = 0xe0
			s[j] = byte(i*64 + j) // every byte value once over the 8 frames
		}
		s[0] = 0xe0 // same group: bytes 0x00..0xff except one, plus 0xe0 eight times
		constant.Observe(pkt(t0.Add(time.Duration(i)*time.Minute), 8, 10, c))
		spread.Observe(pkt(t0.Add(time.Duration(i)*time.Minute), 8, 10, s))
	}
	if g := onlyGroup(t, constant); g.EntropyBits == nil || *g.EntropyBits != 0 {
		t.Errorf("entropy of one repeated byte = %v, want 0", g.EntropyBits)
	}
	if g := onlyGroup(t, spread); g.EntropyBits == nil || *g.EntropyBits < 7.8 {
		t.Errorf("entropy of evenly spread bytes = %v, want close to 8", g.EntropyBits)
	}
}

func TestOtherGroupCountIsBounded(t *testing.T) {
	a := New()
	a.maxOtherGroups = 10
	for i := 0; i < 200; i++ {
		// A different first byte each time, always with RFU bits set.
		a.Observe(pkt(t0.Add(time.Duration(i)*time.Second), 8, 7, []byte{byte(i) | 0x04, 0x80, 0x81, 0x82}))
	}
	if n := len(a.OtherGroups()); n > 10 {
		t.Errorf("groups = %d, want at most 10", n)
	}
	if a.Overview().NotLoRaWAN != 200 {
		t.Errorf("not_lorawan = %d, want 200", a.Overview().NotLoRaWAN)
	}
}

func TestOtherTrafficIDNamesTheGroupOfAPacket(t *testing.T) {
	a := New()
	e := pkt(t0, 8, 7, []byte("hola"))
	a.Observe(e)
	id, ok := OtherTrafficID(e)
	if !ok || id != a.OtherGroups()[0].ID {
		t.Errorf("OtherTrafficID = %q, %v; group id = %q", id, ok, a.OtherGroups()[0].ID)
	}
	if strings.ContainsAny(id, "/ \"?#%") {
		t.Errorf("id %q is not safe in a URL path", id)
	}
	if _, ok := OtherTrafficID(pkt(t0, 8, 10, joinRequest(euiA, 1))); ok {
		t.Error("a Join-Request is not other traffic")
	}
}
