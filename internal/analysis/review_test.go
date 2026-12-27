package analysis

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/electroniccats/chirpcat/internal/core"
)

// dataDown builds an unconfirmed data downlink.
func dataDown(devAddr string, fcnt uint16) []byte {
	p := dataUp(devAddr, fcnt, 2)
	p[0] = 0x60
	return p
}

func pkt500(at time.Time, wideChannel, sf int, payload []byte) *core.PacketEvent {
	e := pkt(at, 0, sf, payload)
	e.FrequencyHz = uint64(903000000 + 1600000*wideChannel)
	e.BandwidthHz = 500000
	return e
}

func TestDownlinksAreNotCountedAsDeviceTransmissions(t *testing.T) {
	a := New()
	for i := 0; i < 20; i++ {
		e := pkt(t0.Add(time.Duration(i)*time.Minute), 0, 7, dataDown("26011bda", uint16(i)))
		e.FrequencyHz, e.BandwidthHz = 923300000, 500000
		a.Observe(e)
	}
	if n := len(a.Devices()); n != 0 {
		t.Errorf("devices = %d, want 0: a downlink is sent by the network, not the device", n)
	}
	if got := a.Overview().ByMType["UnconfirmedDataDown"]; got != 20 {
		t.Errorf("overview counts %d downlinks, want 20", got)
	}
}

func TestNoHoppingIgnoresThe500kHzChannel(t *testing.T) {
	// A sub-band has one 500 kHz channel, so a device hopping over channels
	// 64-71 can only ever be heard on one of them.
	a := New()
	for i := 0; i < 25; i++ {
		a.Observe(pkt500(t0.Add(time.Duration(i)*time.Minute), 1, 8, dataUp("26011bda", uint16(i), 4)))
	}
	if findingFor(a, "addr-26011bda", RuleNoHopping) != nil {
		t.Error("device heard only on a 500 kHz channel: unexpected no-hopping finding")
	}
	// And a 500 kHz packet must not hide a device that never hops on 125 kHz.
	for i := 0; i < 25; i++ {
		a.Observe(pkt(t0.Add(time.Hour+time.Duration(i)*time.Minute), 8, 7, dataUp("26011bda", uint16(100+i), 4)))
	}
	if findingFor(a, "addr-26011bda", RuleNoHopping) == nil {
		t.Error("25 packets on one 125 kHz channel: expected a no-hopping finding")
	}
}

func TestNoHoppingFindingIsWithdrawnWhenASecondChannelAppears(t *testing.T) {
	a := New()
	for i := 0; i < 25; i++ {
		a.Observe(pkt(t0.Add(time.Duration(i)*time.Minute), 8, 7, dataUp("26011bda", uint16(i), 4)))
	}
	if findingFor(a, "addr-26011bda", RuleNoHopping) == nil {
		t.Fatal("expected a no-hopping finding first")
	}
	a.Observe(pkt(t0.Add(time.Hour), 9, 7, dataUp("26011bda", 99, 4)))
	if findingFor(a, "addr-26011bda", RuleNoHopping) != nil {
		t.Error("device used a second channel: the finding should be gone")
	}
}

func TestFrequenciesOffTheChannelPlanAreSeparateChannels(t *testing.T) {
	a := New()
	for i := 0; i < 20; i++ {
		e := pkt(t0.Add(time.Duration(i)*10*time.Second), 0, 10, joinRequest(euiA, uint16(i)))
		e.FrequencyHz = uint64(915200000 + 200000*(i%8)) // above channel 63
		a.Observe(e)
	}
	d, _ := a.Device("eui-" + euiA)
	if d.ChannelsUsed != 8 {
		t.Errorf("channels used = %d, want 8 distinct frequencies", d.ChannelsUsed)
	}
	if findingFor(a, "eui-"+euiA, RuleNoHopping) != nil {
		t.Error("device hopping over 8 off-plan frequencies: unexpected no-hopping finding")
	}
	if findingFor(a, "eui-"+euiA, RuleDwellTime) != nil {
		t.Error("each frequency is used once per 80 s: unexpected dwell finding")
	}
}

func TestDwellLimitDoesNotApplyTo500kHzChannels(t *testing.T) {
	a := New()
	// Two long frames 1 s apart on a 500 kHz channel: digital modulation rules, no dwell limit.
	a.Observe(pkt500(t0, 1, 8, dataUp("26011bda", 1, 240)))
	a.Observe(pkt500(t0.Add(time.Second), 1, 8, dataUp("26011bda", 2, 240)))
	if findingFor(a, "addr-26011bda", RuleDwellTime) != nil {
		t.Error("500 kHz channel: unexpected dwell finding")
	}
	if n := a.Overview().Over400ms; n != 0 {
		t.Errorf("packets over 400 ms = %d, want 0 on a 500 kHz channel", n)
	}
}

func TestDwellWindowEdges(t *testing.T) {
	at20 := New()
	at20.Observe(pkt(t0, 8, 10, joinRequest(euiA, 1)))
	at20.Observe(pkt(t0.Add(20*time.Second), 8, 10, joinRequest(euiA, 2)))
	if findingFor(at20, "eui-"+euiA, RuleDwellTime) != nil {
		t.Error("exactly 20 s apart: the first packet is outside the window")
	}
	at19 := New()
	at19.Observe(pkt(t0, 8, 10, joinRequest(euiA, 1)))
	at19.Observe(pkt(t0.Add(19*time.Second), 8, 10, joinRequest(euiA, 2)))
	if findingFor(at19, "eui-"+euiA, RuleDwellTime) == nil {
		t.Error("19 s apart: expected a dwell finding")
	}
}

func TestClockSteppingBackDoesNotCreateDwellFindings(t *testing.T) {
	a := New()
	a.Observe(pkt(t0.Add(time.Hour), 8, 7, dataUp("26011bda", 1, 4)))
	for i := 0; i < 30; i++ { // one 46 ms frame per minute, stamped an hour earlier
		a.Observe(pkt(t0.Add(time.Duration(i)*time.Minute), 8, 7, dataUp("26011bda", uint16(2+i), 4)))
	}
	if f := findingFor(a, "addr-26011bda", RuleDwellTime); f != nil {
		t.Errorf("unexpected dwell finding after the clock stepped back: %s", f.Detail)
	}
}

func TestIdenticalFrameSentAgainAfterItEndedIsNotADuplicate(t *testing.T) {
	a := New()
	j := joinRequest(euiA, 1) // 370.7 ms on air at SF10
	a.Observe(pkt(t0, 8, 10, j))
	a.Observe(pkt(t0.Add(time.Second), 9, 10, j))
	d, _ := a.Device("eui-" + euiA)
	if d.Packets != 2 || d.Duplicates != 0 {
		t.Errorf("packets=%d duplicates=%d, want 2 and 0: the second copy started after the first ended", d.Packets, d.Duplicates)
	}
}

func TestFramesWithoutACRCAreNotAttributed(t *testing.T) {
	a := New()
	e := pkt(t0, 8, 7, dataUp("26011bda", 1, 4))
	e.Status = core.StatusNoCRC
	a.Observe(e)
	if n := len(a.Devices()); n != 0 {
		t.Errorf("devices = %d, want 0", n)
	}
}

func TestSteadyStateBackoffLimitIsNotAppliedInTheFirst35Hours(t *testing.T) {
	// 26.7 s of joins per day, but only for 30 hours: the device may still
	// be inside the first 11 hours after a reset plus the first 24 h window.
	a := New()
	for i := 0; i < 90; i++ {
		a.Observe(pkt(t0.Add(time.Duration(i)*20*time.Minute), 8+i%8, 10, joinRequest(euiA, uint16(i))))
	}
	if f := findingFor(a, "eui-"+euiA, RuleJoinBackoff); f != nil {
		t.Errorf("unexpected back-off finding within 35 h: %s", f.Detail)
	}
}

func TestPayloadLimitAtDR4(t *testing.T) {
	a := New()
	a.Observe(pkt500(t0, 1, 8, dataUp("26011bda", 1, 243))) // MACPayload 251
	a.Observe(pkt500(t0, 1, 8, dataUp("26011bdb", 1, 242))) // MACPayload 250
	if findingFor(a, "addr-26011bda", RulePayloadSize) == nil {
		t.Error("251 bytes at DR4: expected a payload size finding")
	}
	if findingFor(a, "addr-26011bdb", RulePayloadSize) != nil {
		t.Error("250 bytes at DR4: unexpected payload size finding")
	}
}

func TestPacketStoredAndSeenLiveDuringBootstrapCountsOnceInEitherOrder(t *testing.T) {
	now := time.Now().UTC()
	// Live first, then replayed (covered before); here: replayed first, live after.
	a := New()
	a.BeginBootstrap()
	e := pkt(now, 8, 10, joinRequest(euiA, 1))
	a.Replay(e)
	a.Observe(e)
	a.EndBootstrap()
	if d, _ := a.Device("eui-" + euiA); d.Packets != 1 || d.Duplicates != 0 {
		t.Errorf("packets=%d duplicates=%d, want 1 and 0", d.Packets, d.Duplicates)
	}

	// A live packet stamped earlier than stored history (host clock behind) is not lost.
	b := New()
	b.BeginBootstrap()
	b.Replay(pkt(now.Add(time.Hour), 8, 10, joinRequest(euiA, 1)))
	b.Observe(pkt(now, 9, 10, joinRequest(euiA, 2)))
	b.EndBootstrap()
	if d, _ := b.Device("eui-" + euiA); d.Packets != 2 {
		t.Errorf("packets = %d, want 2", d.Packets)
	}
}

func TestDeviceCountIsBounded(t *testing.T) {
	a := New()
	a.maxDevices = 100
	for i := 0; i < 1000; i++ {
		a.Observe(pkt(t0.Add(time.Duration(i)*time.Second), 8, 7, dataUp(fmt.Sprintf("%08x", 0x26000000+i), 1, 4)))
	}
	o := a.Overview()
	if o.Sessions > 100 {
		t.Errorf("sessions = %d, want at most 100", o.Sessions)
	}
	if o.EvictedDevices != 1000-o.Sessions {
		t.Errorf("evicted = %d with %d kept, want them to add up to 1000", o.EvictedDevices, o.Sessions)
	}
	if _, ok := a.Device("addr-260003e7"); !ok { // the most recent one
		t.Error("the most recently seen device was evicted")
	}
}

func TestJoinGapHistoryIsBounded(t *testing.T) {
	a := New()
	for i := 0; i < maxJoinGaps+500; i++ {
		a.Observe(pkt(t0.Add(time.Duration(i)*3*time.Hour), 8+i%8, 10, joinRequest(euiA, uint16(i))))
	}
	if n := len(a.devices["eui-"+euiA].joinGaps); n > maxJoinGaps {
		t.Errorf("join gaps kept = %d, want at most %d", n, maxJoinGaps)
	}
	if d, _ := a.Device("eui-" + euiA); d.MedianJoinGapS != 10800 {
		t.Errorf("median gap = %.0f s, want 10800", d.MedianJoinGapS)
	}
}

func TestQueryFiltersSortsAndPages(t *testing.T) {
	a := New()
	a.Observe(pkt(t0, 8, 7, joinRequest(euiA, 1)))                                 // JOIN_DATARATE
	a.Observe(pkt(t0.Add(time.Minute), 9, 10, joinRequest("ffeeddccbbaa9988", 1))) // clean
	for i := 0; i < 3; i++ {
		a.Observe(pkt(t0.Add(time.Duration(2+i)*time.Minute), 8+i, 7, dataUp("26011bda", uint16(i), 4)))
	}
	ids := func(q DeviceQuery) string {
		devs, total := a.Query(q)
		var s []string
		for _, d := range devs {
			s = append(s, d.ID)
		}
		return fmt.Sprintf("%d:%s", total, strings.Join(s, ","))
	}
	if got := ids(DeviceQuery{Kind: KindSession}); got != "1:addr-26011bda" {
		t.Errorf("kind filter: %s", got)
	}
	if got := ids(DeviceQuery{Rule: RuleJoinDataRate}); got != "1:eui-"+euiA {
		t.Errorf("rule filter: %s", got)
	}
	if got := ids(DeviceQuery{Search: "DDCCBB"}); got != "1:eui-ffeeddccbbaa9988" {
		t.Errorf("search: %s", got)
	}
	if got := ids(DeviceQuery{Sort: "packets", Limit: 1}); got != "3:addr-26011bda" {
		t.Errorf("sort by packets, limit 1: %s", got)
	}
	if got := ids(DeviceQuery{Sort: "first_seen", Offset: 2}); got != "3:addr-26011bda" {
		t.Errorf("sort by first seen, offset 2: %s", got)
	}
}

func TestEmptyResultsEncodeAsEmptyArrays(t *testing.T) {
	a := New()
	if b, _ := json.Marshal(a.Findings()); string(b) != "[]" {
		t.Errorf("no findings encode as %s, want []", b)
	}
	e := pkt(t0, 0, 10, joinRequest(euiA, 1))
	e.FrequencyHz = 915200000 // off plan: no sub-band
	a.Observe(e)
	d, _ := a.Device("eui-" + euiA)
	if b, _ := json.Marshal(d.SubBands); string(b) != "[]" {
		t.Errorf("no sub-bands encode as %s, want []", b)
	}
}
