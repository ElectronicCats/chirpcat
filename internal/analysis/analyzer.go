package analysis

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/electroniccats/chirpcat/internal/core"
	"github.com/electroniccats/chirpcat/internal/lorawan"
)

// Device kinds. A Join-Request carries a DevEUI and a data frame carries a
// DevAddr. Linking the two needs the Join-Accept, which is encrypted and is a
// downlink, so the two are tracked as separate entries.
const (
	KindOTAA    = "otaa"    // identified by DevEUI, seen sending Join-Requests
	KindSession = "session" // identified by DevAddr, seen sending data frames
)

// Finding categories.
const (
	CategoryRegulatory = "regulatory" // FCC 15.247 / IFT-008-2015
	CategoryLoRaWAN    = "lorawan"    // LoRaWAN specification requirement
	CategoryHygiene    = "hygiene"    // not a rule, worth a look
)

// Rule identifiers.
const (
	RuleDwellTime     = "DWELL_TIME"
	RulePayloadSize   = "PAYLOAD_SIZE"
	RuleNoHopping     = "NO_HOPPING"
	RuleJoinDataRate  = "JOIN_DATARATE"
	RuleDevNonceReuse = "DEVNONCE_REUSE"
	RuleJoinBackoff   = "JOIN_BACKOFF"
	RuleFCntReset     = "FCNT_RESET"
)

// RuleInfo describes one rule and where its limit comes from.
type RuleInfo struct {
	Rule       string   `json:"rule"`
	Category   string   `json:"category"`
	Title      string   `json:"title"`
	References []string `json:"references"`
}

// Rules lists every rule the analyzer applies.
var Rules = []RuleInfo{
	{RuleDwellTime, CategoryRegulatory, "More than 0.4 s on one channel within 20 s",
		[]string{"FCC 47 CFR 15.247(a)(1)(i)", "IFT-008-2015 4.2.1 Cuadro 2"}},
	{RuleNoHopping, CategoryRegulatory, "No channel hopping observed",
		[]string{"FCC 47 CFR 15.247(a)(1)", "IFT-008-2015 4.2.2", "RP002-1.0.3 2.5.2"}},
	{RulePayloadSize, CategoryLoRaWAN, "MACPayload larger than the data rate allows",
		[]string{"RP002-1.0.3 2.5.6 Table 21"}},
	{RuleJoinDataRate, CategoryLoRaWAN, "Join-Request not sent at DR0 or DR4",
		[]string{"RP002-1.0.3 2.5.2"}},
	{RuleJoinBackoff, CategoryLoRaWAN, "Join-Request retries exceed the back-off limit",
		[]string{"LoRaWAN 1.0.2 section 7"}},
	{RuleDevNonceReuse, CategoryLoRaWAN, "DevNonce used more than once",
		[]string{"LoRaWAN 1.0.2 6.2.4"}},
	{RuleFCntReset, CategoryHygiene, "Frame counter went backwards",
		[]string{"LoRaWAN 1.0.2 4.3.1.5"}},
}

var ruleByID = func() map[string]RuleInfo {
	m := make(map[string]RuleInfo, len(Rules))
	for _, r := range Rules {
		m[r.Rule] = r
	}
	return m
}()

const (
	// duplicateSlack: a second copy of a frame that arrives before the first
	// could have finished (its time on air plus this slack) is the same
	// transmission received twice, for example on an adjacent channel.
	duplicateSlack = 250 * time.Millisecond
	// maxJoinGaps bounds the join interval history kept per device.
	maxJoinGaps = 2048
	// defaultMaxDevices bounds memory: past it, the devices heard longest
	// ago are forgotten. One device costs about 1.5 kB.
	defaultMaxDevices = 50000
	// replayOverlap is how many of the newest replayed packets are
	// remembered, to recognise a packet that is both stored and seen live.
	replayOverlap = 4096
	// noHoppingMinPackets is how many transmissions on a single channel are
	// needed before concluding a device does not hop. A device hopping over
	// the eight channels the gateway hears would do this by chance with
	// probability (1/8)^19.
	noHoppingMinPackets = 20
	// LoRaWAN 1.0.2 section 7 back-off limits for retransmitted frames.
	joinBackoffHourLimit   = 36 * time.Second
	joinBackoffDayLimit    = 8700 * time.Millisecond
	joinBackoffSteadyAfter = 35 * time.Hour
	maxEvidence            = 5
	recentPackets          = 50
)

// Finding is one rule that one device was observed breaking, aggregated over
// all occurrences.
type Finding struct {
	Rule       string    `json:"rule"`
	Category   string    `json:"category"`
	Title      string    `json:"title"`
	DeviceID   string    `json:"device_id"`
	Detail     string    `json:"detail"`
	Count      int       `json:"count"`
	FirstSeen  time.Time `json:"first_seen"`
	LastSeen   time.Time `json:"last_seen"`
	Evidence   []string  `json:"evidence"` // packet event IDs
	References []string  `json:"references"`
}

// PacketRef is a short record of one packet kept per device.
type PacketRef struct {
	EventID   string    `json:"event_id"`
	Time      time.Time `json:"time"`
	MType     string    `json:"mtype"`
	Channel   int       `json:"channel"`
	SF        int       `json:"sf"`
	BW        uint32    `json:"bw"`
	RSSI      int       `json:"rssi"`
	SNR       float64   `json:"snr"`
	Size      int       `json:"size"`
	AirtimeMs float64   `json:"airtime_ms"`
	Counter   uint16    `json:"counter"` // DevNonce for joins, FCnt for data
	Duplicate bool      `json:"duplicate,omitempty"`
}

// Activation says how a device got its session, as far as a receiver can
// tell. Only a Join-Request proves OTAA. A data session cannot be tied to a
// Join-Request: the Join-Accept that carries its DevAddr is encrypted with
// the AppKey (LoRaWAN 1.0.2 section 6.2.5).
const (
	ActivationOTAA = "otaa" // sent a Join-Request
	// ActivationABPLikely: the frame counter restarted near 0 while the
	// DevAddr stayed. LoRaWAN 1.0.2 section 4.3.1.5 describes that for the
	// reset of a personalized device. It is not proof: a network may hand
	// the same DevAddr to an OTAA device that joins again.
	ActivationABPLikely = "abp_likely"
	ActivationUnknown   = "unknown"
)

// DeviceSummary is the list view of a device.
type DeviceSummary struct {
	ID              string    `json:"id"`
	Kind            string    `json:"kind"`
	Activation      string    `json:"activation"`
	DevEUI          string    `json:"dev_eui,omitempty"`
	JoinEUI         string    `json:"join_eui,omitempty"`
	DevAddr         string    `json:"dev_addr,omitempty"`
	FirstSeen       time.Time `json:"first_seen"`
	LastSeen        time.Time `json:"last_seen"`
	Packets         int       `json:"packets"`
	Duplicates      int       `json:"duplicates"`
	ChannelsUsed    int       `json:"channels_used"`
	TopChannelShare float64   `json:"top_channel_share"`
	AvgRSSI         float64   `json:"avg_rssi"`
	AvgSNR          float64   `json:"avg_snr"`
	AirtimeMs       float64   `json:"airtime_ms"`
	Joins           int       `json:"joins,omitempty"`
	DistinctNonces  int       `json:"distinct_nonces,omitempty"`
	NonceReuse      int       `json:"nonce_reuse,omitempty"`
	MedianJoinGapS  float64   `json:"median_join_gap_s,omitempty"`
	FCntFirst       uint16    `json:"fcnt_first,omitempty"`
	FCntLast        uint16    `json:"fcnt_last,omitempty"`
	FCntRestarts    int       `json:"fcnt_restarts,omitempty"`
	FCntResets      int       `json:"fcnt_resets,omitempty"`
	FindingRules    []string  `json:"finding_rules"`
}

// DeviceDetail adds histograms, findings and recent packets.
type DeviceDetail struct {
	DeviceSummary
	Channels map[int]int `json:"channels"`
	SFs      map[int]int `json:"spreading_factors"`
	SubBands []int       `json:"sub_bands"`
	Findings []Finding   `json:"findings"`
	Recent   []PacketRef `json:"recent"`
}

// RuleCount is how often a rule fired.
type RuleCount struct {
	Devices     int `json:"devices"`
	Occurrences int `json:"occurrences"`
}

// Overview is the capture-wide summary.
type Overview struct {
	Bootstrapping        bool                 `json:"bootstrapping"`
	Packets              int                  `json:"packets"`
	CRCOk                int                  `json:"crc_ok"`
	CRCBad               int                  `json:"crc_bad"`
	NoCRC                int                  `json:"no_crc"`
	FirstSeen            time.Time            `json:"first_seen"`
	LastSeen             time.Time            `json:"last_seen"`
	ByMType              map[string]int       `json:"by_mtype"`
	BySF                 map[int]int          `json:"by_sf"`
	BySubBand            map[int]int          `json:"by_sub_band"`
	NonLoRaWANDataRate   int                  `json:"non_lorawan_data_rate"`
	NonLoRaWANCodingRate int                  `json:"non_lorawan_coding_rate"`
	NotLoRaWAN           int                  `json:"not_lorawan"`
	OtherGroups          int                  `json:"other_groups"`
	Over400ms            int                  `json:"packets_over_400ms"`
	OTAADevices          int                  `json:"otaa_devices"`
	EvictedDevices       int                  `json:"evicted_devices"`
	Sessions             int                  `json:"sessions"`
	FindingsByRule       map[string]RuleCount `json:"findings_by_rule"`
	Rules                []RuleInfo           `json:"rules"`
}

type winItem struct {
	at  time.Time
	dur time.Duration
}

// window is a sliding time window of airtime.
type window struct {
	items []winItem
	sum   time.Duration
}

// add records dur at time at and returns the total within span ending at at.
func (w *window) add(at time.Time, dur, span time.Duration) time.Duration {
	if n := len(w.items); n > 0 && at.Before(w.items[n-1].at) {
		// The clock stepped back: the old entries cannot be compared.
		w.items, w.sum = w.items[:0], 0
	}
	cut := at.Add(-span)
	i := 0
	for i < len(w.items) && !w.items[i].at.After(cut) {
		w.sum -= w.items[i].dur
		i++
	}
	if i > 0 {
		w.items = append(w.items[:0], w.items[i:]...)
	}
	w.items = append(w.items, winItem{at, dur})
	w.sum += dur
	return w.sum
}

type device struct {
	id, kind                 string
	devEUI, joinEUI, devAddr string
	first, last              time.Time
	packets, duplicates      int
	channels                 map[int]int
	sfs                      map[int]int
	rssiSum                  int64
	snrSum                   float64
	airtime                  time.Duration
	lastPayload              string
	lastPayloadAt            time.Time
	recent                   []PacketRef
	dwell                    map[int]*window
	findings                 map[string]*Finding

	// Join-Request state
	nonces     map[uint16]struct{}
	nonceReuse int
	lastJoin   time.Time
	joinGaps   []float32
	hourWin    window
	dayWin     window

	// data frame state
	fcntSeen     bool
	fcntFirst    uint16
	fcntLast     uint16
	fcntResets   int
	fcntRestarts int // counter came back near 0 on the same DevAddr
}

// Analyzer builds per-device behaviour from packets, in time order.
type Analyzer struct {
	mu       sync.RWMutex
	devices  map[string]*device
	overview Overview

	maxDevices int
	evicted    int

	others         map[string]*otherGroup // traffic that is not LoRaWAN
	maxOtherGroups int

	bootstrapping bool
	pending       []*core.PacketEvent
	pendingIDs    map[core.EventID]struct{}
	replayedIDs   map[core.EventID]struct{} // replayed packets also seen live
	lastReplayed  []core.EventID            // ring of the newest replayed IDs
	replayCount   int
}

// New returns an empty Analyzer.
func New() *Analyzer {
	return &Analyzer{
		maxDevices:     defaultMaxDevices,
		others:         make(map[string]*otherGroup),
		maxOtherGroups: defaultMaxOtherGroups,
		devices:        make(map[string]*device),
		overview: Overview{
			ByMType:   make(map[string]int),
			BySF:      make(map[int]int),
			BySubBand: make(map[int]int),
		},
	}
}

// BeginBootstrap marks the start of loading stored history. Until
// EndBootstrap, packets passed to Observe are held back so that history is
// applied first and everything stays in time order.
func (a *Analyzer) BeginBootstrap() {
	a.mu.Lock()
	a.bootstrapping = true
	a.pendingIDs = make(map[core.EventID]struct{})
	a.replayedIDs = make(map[core.EventID]struct{})
	a.lastReplayed = make([]core.EventID, 0, replayOverlap)
	a.replayCount = 0
	a.mu.Unlock()
}

// Replay applies one stored packet during bootstrap. Packets must be
// replayed in time order.
func (a *Analyzer) Replay(e *core.PacketEvent) {
	a.mu.Lock()
	a.apply(e)
	if _, live := a.pendingIDs[e.EventID]; live {
		a.replayedIDs[e.EventID] = struct{}{}
	}
	if len(a.lastReplayed) < replayOverlap {
		a.lastReplayed = append(a.lastReplayed, e.EventID)
	} else {
		a.lastReplayed[a.replayCount%replayOverlap] = e.EventID
	}
	a.replayCount++
	a.mu.Unlock()
}

// EndBootstrap applies the packets that arrived during bootstrap. A packet
// that was already replayed from storage is skipped: it is recognised by its
// event ID, whichever of the two paths saw it first.
func (a *Analyzer) EndBootstrap() {
	a.mu.Lock()
	for _, id := range a.lastReplayed {
		a.replayedIDs[id] = struct{}{}
	}
	for _, e := range a.pending {
		if _, done := a.replayedIDs[e.EventID]; !done {
			a.apply(e)
		}
	}
	a.pending, a.pendingIDs, a.replayedIDs, a.lastReplayed = nil, nil, nil, nil
	a.bootstrapping = false
	a.mu.Unlock()
}

// Observe applies one live packet.
func (a *Analyzer) Observe(e *core.PacketEvent) {
	a.mu.Lock()
	if a.bootstrapping {
		a.pending = append(a.pending, e)
		a.pendingIDs[e.EventID] = struct{}{}
	} else {
		a.apply(e)
	}
	a.mu.Unlock()
}

func (a *Analyzer) apply(e *core.PacketEvent) {
	o := &a.overview
	o.Packets++
	if o.FirstSeen.IsZero() || e.Timestamp.Before(o.FirstSeen) {
		o.FirstSeen = e.Timestamp
	}
	if e.Timestamp.After(o.LastSeen) {
		o.LastSeen = e.Timestamp
	}
	switch e.Status {
	case core.StatusCRCOk:
		o.CRCOk++
	case core.StatusCRCCError:
		o.CRCBad++
		return // content of a frame that failed its CRC cannot be trusted
	default:
		o.NoCRC++
		return
	}

	o.BySF[e.SpreadingFactor]++
	channel, onPlan := US915UplinkChannel(e.FrequencyHz, e.BandwidthHz)
	if onPlan {
		o.BySubBand[SubBand(channel)]++
	} else {
		// Off the channel plan: key by frequency so that different
		// frequencies stay different channels.
		channel = -int(e.FrequencyHz / 1000)
	}
	dr := UplinkDataRate(e.SpreadingFactor, e.BandwidthHz)
	if dr < 0 {
		o.NonLoRaWANDataRate++
	}
	airtime := TimeOnAir(e.SpreadingFactor, e.BandwidthHz, e.CodingRate, len(e.RawPayload))
	if e.BandwidthHz < 250000 && airtime > DwellLimit {
		o.Over400ms++
	}

	// A frame that cannot be LoRaWAN belongs to no device: it is analysed
	// with the other traffic instead.
	reasons := notLoRaWAN(e)
	if len(reasons) > 0 {
		o.NotLoRaWAN++
		a.observeOther(e, reasons, channel, airtime)
	}

	// RP002-1.0.3 2.5.2: LoRaWAN uplinks use coding rate 4/5.
	if e.CodingRate != "" && e.CodingRate != "4/5" {
		o.NonLoRaWANCodingRate++
		return
	}

	frame, err := lorawan.Parse(e.RawPayload)
	if frame == nil {
		o.ByMType["TooShort"]++
		return
	}
	o.ByMType[frame.MType.String()]++
	if err != nil || len(reasons) > 0 {
		return // wrong length for its type, or not LoRaWAN: not attributable
	}

	var d *device
	var counter uint16
	switch {
	case frame.MType == lorawan.MTypeJoinRequest:
		d = a.device("eui-"+frame.DevEUI, KindOTAA)
		d.devEUI, d.joinEUI = frame.DevEUI, frame.JoinEUI
		counter = frame.DevNonce
	case frame.MType.IsData() && frame.MType.IsUplink():
		// A downlink is sent by the network, not by the device.
		d = a.device("addr-"+frame.DevAddr, KindSession)
		d.devAddr = frame.DevAddr
		counter = frame.FCnt
	default:
		return
	}

	ref := PacketRef{
		EventID: string(e.EventID), Time: e.Timestamp, MType: frame.MType.String(),
		Channel: channel, SF: e.SpreadingFactor, BW: e.BandwidthHz,
		RSSI: e.RSSI, SNR: e.SNR, Size: len(e.RawPayload),
		AirtimeMs: float64(airtime) / float64(time.Millisecond), Counter: counter,
	}

	payload := string(e.RawPayload)
	if gap := e.Timestamp.Sub(d.lastPayloadAt); payload == d.lastPayload && gap >= 0 && gap <= airtime+duplicateSlack {
		d.duplicates++
		ref.Duplicate = true
		d.remember(ref)
		return
	}
	d.lastPayload, d.lastPayloadAt = payload, e.Timestamp

	if d.packets == 0 {
		d.first = e.Timestamp
	}
	d.last = e.Timestamp
	d.packets++
	d.channels[channel]++
	d.sfs[e.SpreadingFactor]++
	d.rssiSum += int64(e.RSSI)
	d.snrSum += e.SNR
	d.airtime += airtime
	d.remember(ref)

	a.checkDwell(d, e, channel, airtime)
	a.checkPayloadSize(d, e, dr)
	a.checkHopping(d, e)
	if d.kind == KindOTAA {
		a.checkJoin(d, e, frame, dr, airtime)
	} else {
		a.checkFCnt(d, e, frame)
	}
}

func (a *Analyzer) device(id, kind string) *device {
	d, ok := a.devices[id]
	if !ok {
		d = &device{
			id: id, kind: kind,
			channels: make(map[int]int),
			sfs:      make(map[int]int),
			dwell:    make(map[int]*window),
			findings: make(map[string]*Finding),
		}
		if kind == KindOTAA {
			d.nonces = make(map[uint16]struct{})
		}
		a.devices[id] = d
		if a.maxDevices > 0 && len(a.devices) > a.maxDevices {
			a.evictOldest(d)
		}
	}
	return d
}

// evictOldest forgets the tenth of the devices that were heard longest ago.
func (a *Analyzer) evictOldest(keep *device) {
	all := make([]*device, 0, len(a.devices))
	for _, d := range a.devices {
		if d != keep {
			all = append(all, d)
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].last.Before(all[j].last) })
	n := len(a.devices) / 10
	if n < 1 {
		n = 1
	}
	if n > len(all) {
		n = len(all)
	}
	for _, d := range all[:n] {
		delete(a.devices, d.id)
		a.evicted++
	}
}

// channelLabel names a channel key: a plan channel number, or the frequency
// of a transmission off the plan.
func channelLabel(channel int) string {
	if channel < 0 {
		return fmt.Sprintf("%.1f MHz (off the channel plan)", float64(-channel)/1000)
	}
	return fmt.Sprintf("channel %d", channel)
}

func (d *device) remember(ref PacketRef) {
	if len(d.recent) >= recentPackets {
		d.recent = append(d.recent[:0], d.recent[1:]...)
	}
	d.recent = append(d.recent, ref)
}

// flag records one occurrence of a rule for a device.
func (d *device) flag(rule string, e *core.PacketEvent, detail string) {
	f, ok := d.findings[rule]
	if !ok {
		info := ruleByID[rule]
		f = &Finding{
			Rule: rule, Category: info.Category, Title: info.Title,
			DeviceID: d.id, FirstSeen: e.Timestamp, References: info.References,
		}
		d.findings[rule] = f
	}
	f.Count++
	f.LastSeen = e.Timestamp
	f.Detail = detail
	if len(f.Evidence) < maxEvidence {
		f.Evidence = append(f.Evidence, string(e.EventID))
	}
}

func msOf(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

// checkDwell applies the 0.4 s per 20 s per channel limit. It only applies
// to hopping channels narrower than 250 kHz; a 500 kHz channel falls under
// the digital modulation rules, which have no dwell limit.
func (a *Analyzer) checkDwell(d *device, e *core.PacketEvent, channel int, airtime time.Duration) {
	if e.BandwidthHz >= 250000 {
		return
	}
	w, ok := d.dwell[channel]
	if !ok {
		w = &window{}
		d.dwell[channel] = w
	}
	total := w.add(e.Timestamp, airtime, DwellWindow)
	if total <= DwellLimit {
		return
	}
	if airtime > DwellLimit {
		d.flag(RuleDwellTime, e, fmt.Sprintf("one %d byte packet at SF%d is %.0f ms on air (limit 400 ms)",
			len(e.RawPayload), e.SpreadingFactor, msOf(airtime)))
		return
	}
	d.flag(RuleDwellTime, e, fmt.Sprintf("%d packets on %s within 20 s add up to %.0f ms on air (limit 400 ms)",
		len(w.items), channelLabel(channel), msOf(total)))
}

func (a *Analyzer) checkPayloadSize(d *device, e *core.PacketEvent, dr int) {
	limit, ok := MaxMACPayload(dr)
	if !ok {
		return
	}
	macPayload := len(e.RawPayload) - 5 // without MHDR and MIC
	if macPayload > limit {
		d.flag(RulePayloadSize, e, fmt.Sprintf("MACPayload of %d bytes at DR%d (maximum %d)", macPayload, dr, limit))
	}
}

// checkHopping looks only at hopping channels. The 500 kHz channels (64-71)
// are left out: a sub-band has one of them, so a device that hops over all
// eight can only ever be heard on one.
func (a *Analyzer) checkHopping(d *device, e *core.PacketEvent) {
	packets, distinct, only := 0, 0, 0
	for c, n := range d.channels {
		if c >= 64 {
			continue
		}
		packets += n
		distinct++
		only = c
	}
	if packets < noHoppingMinPackets || distinct != 1 {
		delete(d.findings, RuleNoHopping)
		return
	}
	f, ok := d.findings[RuleNoHopping]
	if !ok {
		d.flag(RuleNoHopping, e, "")
		f = d.findings[RuleNoHopping]
	}
	f.Count = packets
	f.LastSeen = e.Timestamp
	f.Detail = fmt.Sprintf("all %d packets on 125 kHz channels were sent on %s", packets, channelLabel(only))
}

func (a *Analyzer) checkJoin(d *device, e *core.PacketEvent, frame *lorawan.Frame, dr int, airtime time.Duration) {
	if !d.lastJoin.IsZero() {
		if len(d.joinGaps) >= maxJoinGaps {
			d.joinGaps = append(d.joinGaps[:0], d.joinGaps[1:]...)
		}
		d.joinGaps = append(d.joinGaps, float32(e.Timestamp.Sub(d.lastJoin).Seconds()))
	}
	d.lastJoin = e.Timestamp

	// RP002-1.0.3 2.5.2: Join-Requests use DR0 on 125 kHz channels and DR4
	// on 500 kHz channels.
	if dr != 0 && dr != 4 {
		d.flag(RuleJoinDataRate, e, fmt.Sprintf("Join-Request at SF%d / %d kHz", e.SpreadingFactor, e.BandwidthHz/1000))
	}

	if _, used := d.nonces[frame.DevNonce]; used {
		d.nonceReuse++
		d.flag(RuleDevNonceReuse, e, fmt.Sprintf("DevNonce %d was used before", frame.DevNonce))
	}
	d.nonces[frame.DevNonce] = struct{}{}

	// LoRaWAN 1.0.2 section 7. The gateway hears only part of the band, so
	// the airtime measured here is a lower bound on what the device sent.
	hour := d.hourWin.add(e.Timestamp, airtime, time.Hour)
	day := d.dayWin.add(e.Timestamp, airtime, 24*time.Hour)
	switch {
	case hour > joinBackoffHourLimit:
		d.flag(RuleJoinBackoff, e, fmt.Sprintf("%.1f s of Join-Requests heard in one hour (limit 36 s in any hour)", hour.Seconds()))
	case day > joinBackoffDayLimit && e.Timestamp.Sub(d.first) > joinBackoffSteadyAfter:
		d.flag(RuleJoinBackoff, e, fmt.Sprintf("%.1f s of Join-Requests heard in 24 h (limit 8.7 s per 24 h after the first 11 hours, unless the device was reset)", day.Seconds()))
	}
}

func (a *Analyzer) checkFCnt(d *device, e *core.PacketEvent, frame *lorawan.Frame) {
	if !frame.MType.IsUplink() {
		return
	}
	if !d.fcntSeen {
		d.fcntFirst = frame.FCnt
	}
	if d.fcntSeen && frame.FCnt < d.fcntLast {
		rollover := d.fcntLast >= 0xff00 && frame.FCnt < 0x0100
		if !rollover {
			d.fcntResets++
			if frame.FCnt <= 5 && d.fcntLast >= 16 {
				d.fcntRestarts++
			}
			d.flag(RuleFCntReset, e, fmt.Sprintf("FCnt went from %d to %d", d.fcntLast, frame.FCnt))
		}
	}
	d.fcntSeen, d.fcntLast = true, frame.FCnt
}

func (d *device) summary() DeviceSummary {
	s := DeviceSummary{
		ID: d.id, Kind: d.kind, DevEUI: d.devEUI, JoinEUI: d.joinEUI, DevAddr: d.devAddr,
		FirstSeen: d.first, LastSeen: d.last, Packets: d.packets, Duplicates: d.duplicates,
		ChannelsUsed: len(d.channels), AirtimeMs: msOf(d.airtime),
		NonceReuse: d.nonceReuse, FCntFirst: d.fcntFirst, FCntLast: d.fcntLast,
		FCntResets: d.fcntResets, FCntRestarts: d.fcntRestarts, Activation: d.activation(),
		FindingRules: make([]string, 0, len(d.findings)),
	}
	if d.packets > 0 {
		top := 0
		for _, n := range d.channels {
			if n > top {
				top = n
			}
		}
		s.TopChannelShare = float64(top) / float64(d.packets)
		s.AvgRSSI = float64(d.rssiSum) / float64(d.packets)
		s.AvgSNR = d.snrSum / float64(d.packets)
	}
	if d.kind == KindOTAA {
		s.Joins = d.packets
		s.DistinctNonces = len(d.nonces)
		if n := len(d.joinGaps); n > 0 {
			gaps := append([]float32(nil), d.joinGaps...)
			sort.Slice(gaps, func(i, j int) bool { return gaps[i] < gaps[j] })
			s.MedianJoinGapS = float64(gaps[n/2])
		}
	}
	for rule := range d.findings {
		s.FindingRules = append(s.FindingRules, rule)
	}
	sort.Strings(s.FindingRules)
	return s
}

func (d *device) activation() string {
	switch {
	case d.kind == KindOTAA:
		return ActivationOTAA
	case d.fcntRestarts > 0:
		return ActivationABPLikely
	}
	return ActivationUnknown
}

// DeviceQuery filters and pages the device list.
type DeviceQuery struct {
	Kind       string // "", KindOTAA or KindSession
	Activation string // "", or one of the Activation constants
	Rule       string // only devices with this finding
	Search     string // substring of DevEUI, JoinEUI or DevAddr
	Sort       string // "last_seen" (default), "packets", "findings", "first_seen"
	Limit      int
	Offset     int
}

// Query returns the matching devices and the total number that matched.
func (a *Analyzer) Query(q DeviceQuery) ([]DeviceSummary, int) {
	a.mu.RLock()
	search := strings.ToLower(q.Search)
	matched := make([]*device, 0, len(a.devices))
	for _, d := range a.devices {
		if d.packets == 0 {
			continue
		}
		if q.Kind != "" && d.kind != q.Kind {
			continue
		}
		if q.Activation != "" && d.activation() != q.Activation {
			continue
		}
		if q.Rule != "" {
			if _, ok := d.findings[q.Rule]; !ok {
				continue
			}
		}
		if search != "" && !strings.Contains(d.devEUI, search) && !strings.Contains(d.joinEUI, search) && !strings.Contains(d.devAddr, search) {
			continue
		}
		matched = append(matched, d)
	}
	sort.Slice(matched, func(i, j int) bool {
		x, y := matched[i], matched[j]
		switch q.Sort {
		case "packets":
			if x.packets != y.packets {
				return x.packets > y.packets
			}
		case "findings":
			if len(x.findings) != len(y.findings) {
				return len(x.findings) > len(y.findings)
			}
			if x.packets != y.packets {
				return x.packets > y.packets
			}
		case "first_seen":
			if !x.first.Equal(y.first) {
				return x.first.Before(y.first)
			}
		default:
			if !x.last.Equal(y.last) {
				return x.last.After(y.last)
			}
		}
		return x.id < y.id
	})
	total := len(matched)
	if q.Offset > total {
		q.Offset = total
	}
	matched = matched[q.Offset:]
	if q.Limit > 0 && q.Limit < len(matched) {
		matched = matched[:q.Limit]
	}
	out := make([]DeviceSummary, len(matched))
	for i, d := range matched {
		out[i] = d.summary()
	}
	a.mu.RUnlock()
	return out, total
}

// Devices returns every device, most recently seen first.
func (a *Analyzer) Devices() []DeviceSummary {
	out, _ := a.Query(DeviceQuery{})
	return out
}

// Device returns the detail of one device.
func (a *Analyzer) Device(id string) (DeviceDetail, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	d, ok := a.devices[id]
	if !ok || d.packets == 0 {
		return DeviceDetail{}, false
	}
	det := DeviceDetail{
		DeviceSummary: d.summary(),
		Channels:      make(map[int]int, len(d.channels)),
		SFs:           make(map[int]int, len(d.sfs)),
		Findings:      d.sortedFindings(),
		Recent:        append([]PacketRef(nil), d.recent...),
	}
	det.SubBands = []int{}
	subBands := make(map[int]bool)
	for c, n := range d.channels {
		det.Channels[c] = n
		if c >= 0 {
			subBands[SubBand(c)] = true
		}
	}
	for sb := range subBands {
		det.SubBands = append(det.SubBands, sb)
	}
	sort.Ints(det.SubBands)
	for sf, n := range d.sfs {
		det.SFs[sf] = n
	}
	return det, true
}

func (d *device) sortedFindings() []Finding {
	out := make([]Finding, 0, len(d.findings))
	for _, f := range d.findings {
		c := *f
		c.Evidence = append([]string(nil), f.Evidence...)
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Rule < out[j].Rule })
	return out
}

// Findings returns every finding, most occurrences first.
func (a *Analyzer) Findings() []Finding {
	a.mu.RLock()
	out := []Finding{}
	for _, d := range a.devices {
		out = append(out, d.sortedFindings()...)
	}
	a.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		if out[i].DeviceID != out[j].DeviceID {
			return out[i].DeviceID < out[j].DeviceID
		}
		return out[i].Rule < out[j].Rule
	})
	return out
}

// Overview returns the capture-wide summary.
func (a *Analyzer) Overview() Overview {
	a.mu.RLock()
	defer a.mu.RUnlock()
	o := a.overview
	o.Bootstrapping = a.bootstrapping
	o.EvictedDevices = a.evicted
	o.OtherGroups = len(a.others)
	o.Rules = Rules
	o.ByMType = copyMap(a.overview.ByMType)
	o.BySF = copyMap(a.overview.BySF)
	o.BySubBand = copyMap(a.overview.BySubBand)
	o.FindingsByRule = make(map[string]RuleCount)
	for _, d := range a.devices {
		if d.packets == 0 {
			continue
		}
		if d.kind == KindOTAA {
			o.OTAADevices++
		} else {
			o.Sessions++
		}
		for rule, f := range d.findings {
			c := o.FindingsByRule[rule]
			c.Devices++
			c.Occurrences += f.Count
			o.FindingsByRule[rule] = c
		}
	}
	return o
}

func copyMap[K comparable](m map[K]int) map[K]int {
	out := make(map[K]int, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
