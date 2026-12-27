package analysis

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"testing"
	"time"

	"github.com/electroniccats/chirpcat/internal/core"
)

var t0 = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

var eventSeq int

// ch125 returns the centre frequency of a 125 kHz uplink channel.
func ch125(n int) uint64 { return uint64(902300000 + 200000*n) }

func reverse(b []byte) []byte {
	out := make([]byte, len(b))
	for i := range b {
		out[len(b)-1-i] = b[i]
	}
	return out
}

func mustHex(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}

// joinRequest builds a 23 byte Join-Request PHY payload.
func joinRequest(devEUI string, nonce uint16) []byte {
	p := []byte{0x00}
	p = append(p, reverse(mustHex("70b3d57ed0000001"))...)
	p = append(p, reverse(mustHex(devEUI))...)
	p = binary.LittleEndian.AppendUint16(p, nonce)
	return append(p, 0xde, 0xad, byte(nonce>>8), byte(nonce))
}

// dataUp builds an unconfirmed data uplink with frmLen bytes of FRMPayload.
func dataUp(devAddr string, fcnt uint16, frmLen int) []byte {
	p := []byte{0x40}
	p = append(p, reverse(mustHex(devAddr))...)
	p = append(p, 0x00)
	p = binary.LittleEndian.AppendUint16(p, fcnt)
	p = append(p, 0x01)
	p = append(p, make([]byte, frmLen)...)
	return append(p, 0xbe, 0xef, byte(fcnt>>8), byte(fcnt))
}

func pkt(at time.Time, channel, sf int, payload []byte) *core.PacketEvent {
	eventSeq++
	return &core.PacketEvent{
		EventID:         core.EventID(fmt.Sprintf("ev-%d", eventSeq)),
		Timestamp:       at,
		FrequencyHz:     ch125(channel),
		BandwidthHz:     125000,
		SpreadingFactor: sf,
		CodingRate:      "4/5",
		RSSI:            -80,
		SNR:             7.5,
		Status:          core.StatusCRCOk,
		RawPayload:      payload,
	}
}

func findingFor(a *Analyzer, deviceID, rule string) *Finding {
	for _, f := range a.Findings() {
		if f.DeviceID == deviceID && f.Rule == rule {
			return &f
		}
	}
	return nil
}

const euiA = "0004a30b001a2b3c"

func TestJoinRequestsAreGroupedByDevEUI(t *testing.T) {
	a := New()
	a.Observe(pkt(t0, 8, 10, joinRequest(euiA, 1)))
	a.Observe(pkt(t0.Add(time.Minute), 9, 10, joinRequest(euiA, 2)))
	a.Observe(pkt(t0.Add(2*time.Minute), 10, 10, joinRequest(euiA, 3)))
	a.Observe(pkt(t0.Add(3*time.Minute), 10, 10, joinRequest("ffeeddccbbaa9988", 9)))

	d, ok := a.Device("eui-" + euiA)
	if !ok {
		t.Fatalf("device eui-%s not found; have %d devices", euiA, len(a.Devices()))
	}
	if d.Kind != KindOTAA || d.DevEUI != euiA || d.JoinEUI != "70b3d57ed0000001" {
		t.Errorf("identity = %s %s %s", d.Kind, d.DevEUI, d.JoinEUI)
	}
	if d.Packets != 3 || d.Joins != 3 || d.DistinctNonces != 3 {
		t.Errorf("packets=%d joins=%d nonces=%d, want 3 3 3", d.Packets, d.Joins, d.DistinctNonces)
	}
	if d.ChannelsUsed != 3 || d.Channels[8] != 1 || d.Channels[9] != 1 || d.Channels[10] != 1 {
		t.Errorf("channels = %v", d.Channels)
	}
	if len(d.Recent) != 3 || d.Recent[0].EventID == "" {
		t.Errorf("recent packets = %+v", d.Recent)
	}
	if len(a.Devices()) != 2 {
		t.Errorf("devices = %d, want 2", len(a.Devices()))
	}
}

func TestDataFramesAreGroupedByDevAddr(t *testing.T) {
	a := New()
	a.Observe(pkt(t0, 8, 7, dataUp("26011bda", 10, 4)))
	a.Observe(pkt(t0.Add(time.Minute), 12, 7, dataUp("26011bda", 11, 4)))

	d, ok := a.Device("addr-26011bda")
	if !ok {
		t.Fatal("device addr-26011bda not found")
	}
	if d.Kind != KindSession || d.DevAddr != "26011bda" || d.Packets != 2 || d.FCntLast != 11 {
		t.Errorf("got kind=%s addr=%s packets=%d fcnt=%d", d.Kind, d.DevAddr, d.Packets, d.FCntLast)
	}
}

func TestFramesWithBadCRCAreNotAttributedToADevice(t *testing.T) {
	a := New()
	bad := pkt(t0, 8, 7, dataUp("26011bda", 10, 4))
	bad.Status = core.StatusCRCCError
	a.Observe(bad)

	if n := len(a.Devices()); n != 0 {
		t.Errorf("devices = %d, want 0", n)
	}
	o := a.Overview()
	if o.Packets != 1 || o.CRCBad != 1 {
		t.Errorf("overview packets=%d crc_bad=%d, want 1 1", o.Packets, o.CRCBad)
	}
}

func TestSameFrameHeardTwiceCountsOnce(t *testing.T) {
	a := New()
	j := joinRequest(euiA, 1)
	a.Observe(pkt(t0, 8, 10, j))
	a.Observe(pkt(t0.Add(100*time.Millisecond), 9, 10, j)) // ghost on the next channel

	d, _ := a.Device("eui-" + euiA)
	if d.Packets != 1 || d.Duplicates != 1 || d.ChannelsUsed != 1 {
		t.Errorf("packets=%d duplicates=%d channels=%d, want 1 1 1", d.Packets, d.Duplicates, d.ChannelsUsed)
	}
}

func TestSinglePacketOver400msIsADwellFinding(t *testing.T) {
	a := New()
	long := pkt(t0, 8, 10, dataUp("26011bda", 1, 30)) // 43 bytes at SF10
	a.Observe(long)

	f := findingFor(a, "addr-26011bda", RuleDwellTime)
	if f == nil {
		t.Fatal("no dwell time finding")
	}
	if f.Category != CategoryRegulatory || f.Count != 1 {
		t.Errorf("category=%s count=%d", f.Category, f.Count)
	}
	if len(f.Evidence) != 1 || f.Evidence[0] != string(long.EventID) {
		t.Errorf("evidence = %v, want [%s]", f.Evidence, long.EventID)
	}
}

func TestTwoPacketsOnOneChannelWithin20sAreADwellFinding(t *testing.T) {
	// Each SF10 join request is 370.7 ms on air; two make 741 ms.
	sameChannel := New()
	sameChannel.Observe(pkt(t0, 8, 10, joinRequest(euiA, 1)))
	sameChannel.Observe(pkt(t0.Add(10*time.Second), 8, 10, joinRequest(euiA, 2)))
	if findingFor(sameChannel, "eui-"+euiA, RuleDwellTime) == nil {
		t.Error("same channel within 20 s: expected a dwell time finding")
	}

	otherChannel := New()
	otherChannel.Observe(pkt(t0, 8, 10, joinRequest(euiA, 1)))
	otherChannel.Observe(pkt(t0.Add(10*time.Second), 9, 10, joinRequest(euiA, 2)))
	if findingFor(otherChannel, "eui-"+euiA, RuleDwellTime) != nil {
		t.Error("different channels: unexpected dwell time finding")
	}

	spaced := New()
	spaced.Observe(pkt(t0, 8, 10, joinRequest(euiA, 1)))
	spaced.Observe(pkt(t0.Add(25*time.Second), 8, 10, joinRequest(euiA, 2)))
	if findingFor(spaced, "eui-"+euiA, RuleDwellTime) != nil {
		t.Error("25 s apart: unexpected dwell time finding")
	}
}

func TestMACPayloadOverTheDataRateLimitIsAFinding(t *testing.T) {
	a := New()
	// DR3 (SF7) allows 250 bytes of MACPayload. FHDR(7)+FPort(1)+243 = 251.
	a.Observe(pkt(t0, 8, 7, dataUp("26011bda", 1, 243)))
	// 242 bytes of FRMPayload is exactly 250: allowed.
	a.Observe(pkt(t0.Add(time.Minute), 9, 7, dataUp("26011bdb", 1, 242)))

	if findingFor(a, "addr-26011bda", RulePayloadSize) == nil {
		t.Error("251 byte MACPayload at DR3: expected a payload size finding")
	}
	if findingFor(a, "addr-26011bdb", RulePayloadSize) != nil {
		t.Error("250 byte MACPayload at DR3: unexpected payload size finding")
	}
}

func TestDeviceThatNeverChangesChannelIsAFinding(t *testing.T) {
	fixed := New()
	for i := 0; i < 20; i++ {
		fixed.Observe(pkt(t0.Add(time.Duration(i)*time.Minute), 8, 7, dataUp("26011bda", uint16(i), 4)))
	}
	f := findingFor(fixed, "addr-26011bda", RuleNoHopping)
	if f == nil {
		t.Fatal("20 packets on one channel: expected a no-hopping finding")
	}
	if f.Category != CategoryRegulatory {
		t.Errorf("category = %s", f.Category)
	}

	few := New()
	for i := 0; i < 19; i++ {
		few.Observe(pkt(t0.Add(time.Duration(i)*time.Minute), 8, 7, dataUp("26011bda", uint16(i), 4)))
	}
	if findingFor(few, "addr-26011bda", RuleNoHopping) != nil {
		t.Error("19 packets: too few to conclude, unexpected finding")
	}

	hopping := New()
	for i := 0; i < 40; i++ {
		hopping.Observe(pkt(t0.Add(time.Duration(i)*time.Minute), 8+i%8, 7, dataUp("26011bda", uint16(i), 4)))
	}
	if findingFor(hopping, "addr-26011bda", RuleNoHopping) != nil {
		t.Error("device using 8 channels: unexpected no-hopping finding")
	}
}

func TestJoinRequestOutsideDR0IsAFinding(t *testing.T) {
	a := New()
	a.Observe(pkt(t0, 8, 7, joinRequest(euiA, 1)))
	a.Observe(pkt(t0, 9, 10, joinRequest("ffeeddccbbaa9988", 1)))
	dr4 := pkt(t0, 0, 8, joinRequest("1122334455667788", 1))
	dr4.FrequencyHz, dr4.BandwidthHz = 903000000, 500000
	a.Observe(dr4)

	if f := findingFor(a, "eui-"+euiA, RuleJoinDataRate); f == nil || f.Category != CategoryLoRaWAN {
		t.Errorf("join at SF7/125 kHz: finding = %+v", f)
	}
	if findingFor(a, "eui-ffeeddccbbaa9988", RuleJoinDataRate) != nil {
		t.Error("join at DR0: unexpected finding")
	}
	if findingFor(a, "eui-1122334455667788", RuleJoinDataRate) != nil {
		t.Error("join at DR4: unexpected finding")
	}
}

func TestReusedDevNonceIsAFinding(t *testing.T) {
	a := New()
	a.Observe(pkt(t0, 8, 10, joinRequest(euiA, 7)))
	a.Observe(pkt(t0.Add(time.Hour), 9, 10, joinRequest(euiA, 8)))
	a.Observe(pkt(t0.Add(2*time.Hour), 10, 10, joinRequest(euiA, 7)))

	f := findingFor(a, "eui-"+euiA, RuleDevNonceReuse)
	if f == nil || f.Count != 1 {
		t.Fatalf("finding = %+v, want one reuse", f)
	}
	d, _ := a.Device("eui-" + euiA)
	if d.Joins != 3 || d.DistinctNonces != 2 || d.NonceReuse != 1 {
		t.Errorf("joins=%d distinct=%d reuse=%d", d.Joins, d.DistinctNonces, d.NonceReuse)
	}
}

func TestJoinRetriesOverTheBackoffLimitAreAFinding(t *testing.T) {
	// LoRaWAN 1.0.2 section 7 allows at most 36 s of join airtime in any hour.
	// One SF10 join every 30 s is 120 * 0.37 s = 44 s in an hour.
	burst := New()
	for i := 0; i < 120; i++ {
		burst.Observe(pkt(t0.Add(time.Duration(i)*30*time.Second), 8+i%8, 10, joinRequest(euiA, uint16(i))))
	}
	if findingFor(burst, "eui-"+euiA, RuleJoinBackoff) == nil {
		t.Error("44 s of joins in one hour: expected a back-off finding")
	}

	// After the first 35 hours the limit is 8.7 s per 24 h. One join every
	// 20 minutes is 72 * 0.37 s = 26.7 s per day.
	steady := New()
	for i := 0; i < 3*72; i++ {
		steady.Observe(pkt(t0.Add(time.Duration(i)*20*time.Minute), 8+i%8, 10, joinRequest(euiA, uint16(i))))
	}
	if findingFor(steady, "eui-"+euiA, RuleJoinBackoff) == nil {
		t.Error("26.7 s of joins per day for three days: expected a back-off finding")
	}

	// One join every two hours is 12 * 0.37 s = 4.4 s per day: allowed.
	slow := New()
	for i := 0; i < 3*12; i++ {
		slow.Observe(pkt(t0.Add(time.Duration(i)*2*time.Hour), 8+i%8, 10, joinRequest(euiA, uint16(i))))
	}
	if findingFor(slow, "eui-"+euiA, RuleJoinBackoff) != nil {
		t.Error("4.4 s of joins per day: unexpected back-off finding")
	}
}

func TestFrameCounterGoingBackwardsIsAFinding(t *testing.T) {
	a := New()
	a.Observe(pkt(t0, 8, 7, dataUp("26011bda", 100, 4)))
	a.Observe(pkt(t0.Add(time.Minute), 9, 7, dataUp("26011bda", 101, 4)))
	a.Observe(pkt(t0.Add(2*time.Minute), 10, 7, dataUp("26011bda", 3, 4)))
	if findingFor(a, "addr-26011bda", RuleFCntReset) == nil {
		t.Error("FCnt 101 -> 3: expected a frame counter finding")
	}

	rollover := New()
	rollover.Observe(pkt(t0, 8, 7, dataUp("26011bda", 65534, 4)))
	rollover.Observe(pkt(t0.Add(time.Minute), 9, 7, dataUp("26011bda", 2, 4)))
	if findingFor(rollover, "addr-26011bda", RuleFCntReset) != nil {
		t.Error("16 bit rollover: unexpected frame counter finding")
	}
}

func TestPacketsObservedDuringBootstrapAreAppliedAfterIt(t *testing.T) {
	a := New()
	a.BeginBootstrap()
	live := pkt(t0.Add(time.Hour), 9, 10, joinRequest(euiA, 2))
	a.Observe(live) // arrives while history is still loading
	a.Replay(pkt(t0, 8, 10, joinRequest(euiA, 1)))
	// A packet stored before the history query ran shows up on both paths.
	a.Replay(live)
	if !a.Overview().Bootstrapping {
		t.Error("overview should report bootstrapping")
	}
	a.EndBootstrap()

	d, ok := a.Device("eui-" + euiA)
	if !ok || d.Packets != 2 || d.Duplicates != 0 {
		t.Fatalf("device = %+v, want 2 packets and no duplicates", d)
	}
	if !d.FirstSeen.Equal(t0) || !d.LastSeen.Equal(t0.Add(time.Hour)) {
		t.Errorf("first=%s last=%s", d.FirstSeen, d.LastSeen)
	}
	if a.Overview().Bootstrapping {
		t.Error("overview should not report bootstrapping after EndBootstrap")
	}
}

func TestOverviewCountsFrameTypesAndFindings(t *testing.T) {
	a := New()
	a.Observe(pkt(t0, 8, 7, joinRequest(euiA, 1)))
	a.Observe(pkt(t0.Add(time.Minute), 9, 7, dataUp("26011bda", 1, 4)))
	a.Observe(pkt(t0.Add(2*time.Minute), 9, 12, []byte{0xe0, 1, 2, 3, 4, 5, 6, 7})) // proprietary, SF12

	o := a.Overview()
	if o.Packets != 3 || o.CRCOk != 3 {
		t.Errorf("packets=%d crc_ok=%d", o.Packets, o.CRCOk)
	}
	if o.ByMType["JoinRequest"] != 1 || o.ByMType["UnconfirmedDataUp"] != 1 || o.ByMType["Proprietary"] != 1 {
		t.Errorf("by mtype = %v", o.ByMType)
	}
	if o.OTAADevices != 1 || o.Sessions != 1 {
		t.Errorf("otaa=%d sessions=%d", o.OTAADevices, o.Sessions)
	}
	if o.NonLoRaWANDataRate != 1 {
		t.Errorf("non LoRaWAN data rate packets = %d, want 1 (SF12 on 125 kHz)", o.NonLoRaWANDataRate)
	}
	if o.FindingsByRule[RuleJoinDataRate].Devices != 1 {
		t.Errorf("findings by rule = %v", o.FindingsByRule)
	}
	if o.BySubBand[2] != 3 {
		t.Errorf("by sub-band = %v", o.BySubBand)
	}
}

// RP002-1.0.3 section 2.5.2: LoRaWAN uplinks use coding rate 4/5. A frame
// with another coding rate is some other LoRa system, even if its first byte
// happens to look like a LoRaWAN header.
func TestFramesWithANonLoRaWANCodingRateAreNotAttributed(t *testing.T) {
	a := New()
	other := pkt(t0, 8, 7, dataUp("26011bda", 1, 4))
	other.CodingRate = "4/7"
	a.Observe(other)
	a.Observe(pkt(t0, 8, 7, []byte{0x40, 0x01})) // shorter than any LoRaWAN frame

	if n := len(a.Devices()); n != 0 {
		t.Errorf("devices = %d, want 0", n)
	}
	o := a.Overview()
	if o.NonLoRaWANCodingRate != 1 {
		t.Errorf("non LoRaWAN coding rate packets = %d, want 1", o.NonLoRaWANCodingRate)
	}
	if o.ByMType["TooShort"] != 1 {
		t.Errorf("by mtype = %v, want one TooShort", o.ByMType)
	}
}
