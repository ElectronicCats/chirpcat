package analysis

import (
	"fmt"
	"hash/fnv"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/electroniccats/chirpcat/internal/core"
	"github.com/electroniccats/chirpcat/internal/lorawan"
)

// Kinds of traffic that is not LoRaWAN.
const (
	OtherText        = "text"        // the payload is printable text
	OtherProprietary = "proprietary" // LoRaWAN header with the proprietary message type
	OtherBinary      = "binary"
)

const (
	defaultMaxOtherGroups = 500
	maxOtherLengths       = 16   // payload lengths whose structure is tracked per group
	maxOtherDistinct      = 4096 // distinct payloads counted per group
	maxOtherGaps          = 1024
	maxOtherTexts         = 8
	maxOtherTextLen       = 200
	// minEntropyBytes: below this many bytes a byte entropy says little.
	minEntropyBytes = 256
	// minTextOnlyLen: from this length on, a payload that is all printable
	// text is taken as text even when its first byte is a valid LoRaWAN
	// header. The MIC and the encrypted part of a real frame are printable
	// by chance with a probability below 1 in 10000 at this length.
	minTextOnlyLen = 12
)

// OtherSummary describes one group of frames that are not LoRaWAN. Such
// frames carry no device identity, so they are grouped by what they look
// like: kind, how the payload starts, and modulation. One group can hold
// the transmissions of several devices.
type OtherSummary struct {
	ID               string    `json:"id"`
	Kind             string    `json:"kind"`
	Label            string    `json:"label"`
	Reasons          []string  `json:"reasons"` // why the frames are not LoRaWAN
	SF               int       `json:"sf"`
	BW               uint32    `json:"bw"`
	CodingRate       string    `json:"coding_rate"`
	Packets          int       `json:"packets"`
	DistinctPayloads int       `json:"distinct_payloads"`
	DistinctCapped   bool      `json:"distinct_capped,omitempty"`
	FirstSeen        time.Time `json:"first_seen"`
	LastSeen         time.Time `json:"last_seen"`
	ChannelsUsed     int       `json:"channels_used"`
	MinLength        int       `json:"min_length"`
	MaxLength        int       `json:"max_length"`
	AvgRSSI          float64   `json:"avg_rssi"`
	AvgSNR           float64   `json:"avg_snr"`
	AirtimeMs        float64   `json:"airtime_ms"`
	Over400ms        int       `json:"packets_over_400ms"`
	MedianGapS       float64   `json:"median_gap_s"`
	ExampleHex       string    `json:"example_hex"`
	ExampleText      string    `json:"example_text,omitempty"`
}

// LengthStructure shows, for the frames of one length, which byte positions
// always held the same value and which changed ("??").
type LengthStructure struct {
	Length  int    `json:"length"`
	Packets int    `json:"packets"`
	Mask    string `json:"mask"`
}

// OtherDetail is the full view of one group.
type OtherDetail struct {
	OtherSummary
	Channels map[int]int `json:"channels"`
	SubBands []int       `json:"sub_bands"`
	Lengths  map[int]int `json:"lengths"`
	// EntropyBits is the Shannon entropy of the payload bytes, 0 to 8 bits
	// per byte; nil until minEntropyBytes bytes were seen.
	EntropyBits *float64          `json:"entropy_bits"`
	Structure   []LengthStructure `json:"structure"`
	Texts       []string          `json:"texts"`
	Recent      []PacketRef       `json:"recent"`
}

type lengthStat struct {
	count  int
	first  []byte
	varies []bool
}

type otherGroup struct {
	id, kind, label string
	sf              int
	bw              uint32
	cr              string
	reasons         map[string]struct{}
	packets         int
	first, last     time.Time
	channels        map[int]int
	lengths         map[int]int
	structure       map[int]*lengthStat
	rssiSum         int64
	snrSum          float64
	airtime         time.Duration
	over400         int
	distinct        map[uint64]struct{}
	distinctCapped  bool
	byteCount       [256]uint32
	byteTotal       uint64
	gaps            []float32
	texts           []string
	example         []byte
	recent          []PacketRef
}

// notLoRaWAN lists the reasons why a received frame cannot be a LoRaWAN
// uplink. Empty means it is plausible.
func notLoRaWAN(e *core.PacketEvent) []string {
	var out []string
	if e.CodingRate != "" && e.CodingRate != "4/5" {
		out = append(out, fmt.Sprintf("coding rate %s; LoRaWAN uplinks use 4/5 (RP002-1.0.3 2.5.2)", e.CodingRate))
	}
	out = append(out, lorawan.HeaderProblems(e.RawPayload)...)
	if len(out) == 0 && len(e.RawPayload) >= minTextOnlyLen && isText(e.RawPayload) {
		out = append(out, "the whole payload is printable text, which an encrypted LoRaWAN frame is not")
	}
	return out
}

// NotLoRaWANReasons lists the reasons why a received frame cannot be a
// LoRaWAN uplink; empty when it is plausible. A plausible frame is not
// proven genuine: that takes the MIC, which needs the device keys.
func NotLoRaWANReasons(e *core.PacketEvent) []string { return notLoRaWAN(e) }

// EscapeText renders a text payload on one line, with control characters
// written as escapes.
func EscapeText(p []byte) string { return escapeText(p) }

// isText reports whether a payload is printable ASCII, allowing tab, line
// ends and ESC (terminal control sequences).
func isText(p []byte) bool {
	if len(p) < 3 {
		return false
	}
	for _, b := range p {
		if (b < 0x20 || b > 0x7e) && b != '\t' && b != '\n' && b != '\r' && b != 0x1b {
			return false
		}
	}
	return true
}

// escapeText renders a text payload on one line.
func escapeText(p []byte) string {
	var sb strings.Builder
	for _, b := range p {
		switch {
		case b == '\\':
			sb.WriteString(`\\`)
		case b == '\n':
			sb.WriteString(`\n`)
		case b == '\r':
			sb.WriteString(`\r`)
		case b == '\t':
			sb.WriteString(`\t`)
		case b < 0x20 || b > 0x7e:
			fmt.Fprintf(&sb, `\x%02x`, b)
		default:
			sb.WriteByte(b)
		}
		if sb.Len() >= maxOtherTextLen {
			sb.WriteString("...")
			break
		}
	}
	return sb.String()
}

func alnum(s string) string {
	return strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			return r
		}
		return -1
	}, s)
}

// classifyOther returns the group a non-LoRaWAN frame belongs to.
func classifyOther(e *core.PacketEvent, reasons []string) (id, kind, label string) {
	p := e.RawPayload
	var prefix, token string
	switch {
	case isText(p):
		kind, prefix = OtherText, "txt"
		n := 0
		for n < len(p) && n < 8 && alnum(string(p[n])) != "" {
			n++
		}
		token = string(p[:n])
		label = "text"
		if token != "" {
			label = fmt.Sprintf("text %q", token)
		}
		token = strings.ToLower(token)
	case len(reasons) == 1 && len(p) > 0 && lorawan.MType(p[0]>>5) == lorawan.MTypeProprietary:
		kind, prefix, label = OtherProprietary, "prop", "LoRaWAN proprietary message"
		token = fmt.Sprintf("%02x", p[0])
	case len(p) == 0:
		kind, prefix, label, token = OtherBinary, "bin", "empty payload", "empty"
	default:
		kind, prefix = OtherBinary, "bin"
		token = fmt.Sprintf("%02x", p[0])
		label = "binary starting " + token
	}
	if token == "" {
		token = "none"
	}
	cr := alnum(e.CodingRate)
	if cr == "" {
		cr = "na"
	}
	id = fmt.Sprintf("%s-%s-sf%d-bw%d-cr%s", prefix, token, e.SpreadingFactor, e.BandwidthHz/1000, cr)
	return id, kind, label
}

// OtherTrafficID returns the ID of the other-traffic group a frame belongs
// to, and false when the frame is a plausible LoRaWAN uplink. It does not
// look at the CRC status.
func OtherTrafficID(e *core.PacketEvent) (string, bool) {
	reasons := notLoRaWAN(e)
	if len(reasons) == 0 {
		return "", false
	}
	id, _, _ := classifyOther(e, reasons)
	return id, true
}

func (a *Analyzer) observeOther(e *core.PacketEvent, reasons []string, channel int, airtime time.Duration) {
	id, kind, label := classifyOther(e, reasons)
	g := a.others[id]
	if g == nil {
		g = &otherGroup{
			id: id, kind: kind, label: label,
			sf: e.SpreadingFactor, bw: e.BandwidthHz, cr: e.CodingRate,
			reasons:   make(map[string]struct{}),
			channels:  make(map[int]int),
			lengths:   make(map[int]int),
			structure: make(map[int]*lengthStat),
			distinct:  make(map[uint64]struct{}),
			first:     e.Timestamp,
			example:   append([]byte(nil), e.RawPayload...),
		}
		a.others[id] = g
		if a.maxOtherGroups > 0 && len(a.others) > a.maxOtherGroups {
			var oldest *otherGroup
			for _, o := range a.others {
				if o != g && (oldest == nil || o.last.Before(oldest.last)) {
					oldest = o
				}
			}
			if oldest != nil {
				delete(a.others, oldest.id)
			}
		}
	}
	for _, r := range reasons {
		g.reasons[r] = struct{}{}
	}
	if g.packets > 0 {
		if gap := e.Timestamp.Sub(g.last).Seconds(); gap >= 0 {
			if len(g.gaps) >= maxOtherGaps {
				g.gaps = append(g.gaps[:0], g.gaps[1:]...)
			}
			g.gaps = append(g.gaps, float32(gap))
		}
	}
	if e.Timestamp.Before(g.first) {
		g.first = e.Timestamp
	}
	if e.Timestamp.After(g.last) {
		g.last = e.Timestamp
	}
	g.packets++
	g.channels[channel]++
	g.rssiSum += int64(e.RSSI)
	g.snrSum += e.SNR
	g.airtime += airtime
	if e.BandwidthHz < 250000 && airtime > DwellLimit {
		g.over400++
	}

	p := e.RawPayload
	g.lengths[len(p)]++
	st := g.structure[len(p)]
	if st == nil && len(g.structure) < maxOtherLengths {
		st = &lengthStat{first: append([]byte(nil), p...), varies: make([]bool, len(p))}
		g.structure[len(p)] = st
	}
	if st != nil {
		st.count++
		for i, b := range p {
			if b != st.first[i] {
				st.varies[i] = true
			}
		}
	}
	for _, b := range p {
		g.byteCount[b]++
	}
	g.byteTotal += uint64(len(p))

	h := fnv.New64a()
	h.Write(p)
	sum := h.Sum64()
	if _, seen := g.distinct[sum]; !seen {
		if len(g.distinct) < maxOtherDistinct {
			g.distinct[sum] = struct{}{}
			if kind == OtherText && len(g.texts) < maxOtherTexts {
				g.texts = append(g.texts, escapeText(p))
			}
		} else {
			g.distinctCapped = true
		}
	}

	g.recent = append(g.recent, PacketRef{
		EventID: string(e.EventID), Time: e.Timestamp, Channel: channel,
		SF: e.SpreadingFactor, BW: e.BandwidthHz, RSSI: e.RSSI, SNR: e.SNR,
		Size: len(p), AirtimeMs: msOf(airtime),
	})
	if len(g.recent) > recentPackets {
		g.recent = g.recent[len(g.recent)-recentPackets:]
	}
}

func (g *otherGroup) summary() OtherSummary {
	s := OtherSummary{
		ID: g.id, Kind: g.kind, Label: g.label, SF: g.sf, BW: g.bw, CodingRate: g.cr,
		Packets: g.packets, DistinctPayloads: len(g.distinct), DistinctCapped: g.distinctCapped,
		FirstSeen: g.first, LastSeen: g.last, ChannelsUsed: len(g.channels),
		AirtimeMs: msOf(g.airtime), Over400ms: g.over400,
		ExampleHex: fmt.Sprintf("%x", g.example),
		Reasons:    make([]string, 0, len(g.reasons)),
	}
	for r := range g.reasons {
		s.Reasons = append(s.Reasons, r)
	}
	sort.Strings(s.Reasons)
	first := true
	for l := range g.lengths {
		if first || l < s.MinLength {
			s.MinLength = l
		}
		if first || l > s.MaxLength {
			s.MaxLength = l
		}
		first = false
	}
	if g.packets > 0 {
		s.AvgRSSI = float64(g.rssiSum) / float64(g.packets)
		s.AvgSNR = g.snrSum / float64(g.packets)
	}
	if n := len(g.gaps); n > 0 {
		gaps := append([]float32(nil), g.gaps...)
		sort.Slice(gaps, func(i, j int) bool { return gaps[i] < gaps[j] })
		s.MedianGapS = float64(gaps[n/2])
	}
	if g.kind == OtherText {
		s.ExampleText = escapeText(g.example)
	}
	return s
}

func (g *otherGroup) detail() OtherDetail {
	d := OtherDetail{
		OtherSummary: g.summary(),
		Channels:     copyMap(g.channels),
		Lengths:      copyMap(g.lengths),
		SubBands:     []int{},
		Structure:    make([]LengthStructure, 0, len(g.structure)),
		Texts:        append([]string{}, g.texts...),
		Recent:       append([]PacketRef{}, g.recent...),
	}
	subBands := make(map[int]bool)
	for c := range g.channels {
		if c >= 0 {
			subBands[SubBand(c)] = true
		}
	}
	for sb := range subBands {
		d.SubBands = append(d.SubBands, sb)
	}
	sort.Ints(d.SubBands)

	for length, st := range g.structure {
		parts := make([]string, length)
		for i := range parts {
			if st.varies[i] {
				parts[i] = "??"
			} else {
				parts[i] = fmt.Sprintf("%02x", st.first[i])
			}
		}
		d.Structure = append(d.Structure, LengthStructure{Length: length, Packets: st.count, Mask: strings.Join(parts, " ")})
	}
	sort.Slice(d.Structure, func(i, j int) bool {
		if d.Structure[i].Packets != d.Structure[j].Packets {
			return d.Structure[i].Packets > d.Structure[j].Packets
		}
		return d.Structure[i].Length < d.Structure[j].Length
	})

	if g.byteTotal >= minEntropyBytes {
		h := 0.0
		for _, n := range g.byteCount {
			if n > 0 {
				p := float64(n) / float64(g.byteTotal)
				h -= p * math.Log2(p)
			}
		}
		h = math.Round(h*1000) / 1000
		if h == 0 {
			h = 0 // avoid -0
		}
		d.EntropyBits = &h
	}
	return d
}

// OtherGroups lists the groups of traffic that is not LoRaWAN, largest first.
func (a *Analyzer) OtherGroups() []OtherSummary {
	a.mu.RLock()
	out := make([]OtherSummary, 0, len(a.others))
	for _, g := range a.others {
		out = append(out, g.summary())
	}
	a.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].Packets != out[j].Packets {
			return out[i].Packets > out[j].Packets
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// OtherGroup returns one group.
func (a *Analyzer) OtherGroup(id string) (OtherDetail, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	g, ok := a.others[id]
	if !ok {
		return OtherDetail{}, false
	}
	return g.detail(), true
}
