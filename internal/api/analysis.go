package api

import (
	"encoding/csv"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/mux"

	"github.com/electroniccats/chirpcat/internal/analysis"
	"github.com/electroniccats/chirpcat/internal/core"
	"github.com/electroniccats/chirpcat/internal/lorawan"
)

// SetAnalyzer attaches the device analyzer that backs the /devices,
// /findings and /analysis endpoints. Call it before Start.
func (a *API) SetAnalyzer(an *analysis.Analyzer) {
	a.analyzer = an
}

func (a *API) registerAnalysisRoutes(api *mux.Router) {
	api.HandleFunc("/packets/{id}/decode", a.handleDecodePacket).Methods("GET")
	api.HandleFunc("/devices", a.withAnalyzer(a.handleGetDevices)).Methods("GET")
	api.HandleFunc("/devices/{id}", a.withAnalyzer(a.handleGetDevice)).Methods("GET")
	api.HandleFunc("/devices/{id}/packets", a.withAnalyzer(a.handleGetDevicePackets)).Methods("GET")
	api.HandleFunc("/findings", a.withAnalyzer(a.handleGetFindings)).Methods("GET")
	api.HandleFunc("/other", a.withAnalyzer(a.handleGetOtherGroups)).Methods("GET")
	api.HandleFunc("/other/{id}", a.withAnalyzer(a.handleGetOtherGroup)).Methods("GET")
	api.HandleFunc("/other/{id}/packets", a.withAnalyzer(a.handleGetOtherPackets)).Methods("GET")
	api.HandleFunc("/analysis/overview", a.withAnalyzer(a.handleGetOverview)).Methods("GET")
}

func (a *API) withAnalyzer(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if a.analyzer == nil {
			a.respondError(w, http.StatusServiceUnavailable, "analysis is not enabled")
			return
		}
		next(w, r)
	}
}

func queryInt(r *http.Request, name string, def, max int) int {
	v, err := strconv.Atoi(r.URL.Query().Get(name))
	if err != nil || v < 0 {
		return def
	}
	if max > 0 && v > max {
		return max
	}
	return v
}

// queryLimit reads the page size: 100 when absent or zero, at most 1000.
func queryLimit(r *http.Request) int {
	if limit := queryInt(r, "limit", 100, 1000); limit > 0 {
		return limit
	}
	return 100
}

// csvName builds a download file name from the parts that are set, keeping
// only characters that are safe in a header and in a file name.
func csvName(parts ...string) string {
	name := "chirpcat"
	for _, p := range parts {
		p = strings.Map(func(r rune) rune {
			switch {
			case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
				return r
			}
			return -1
		}, p)
		if p != "" {
			name += "-" + p
		}
	}
	return name + ".csv"
}

func csvHeaders(w http.ResponseWriter, name string) *csv.Writer {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	return csv.NewWriter(w)
}

func csvTime(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func csvFloat(v float64, decimals int) string { return strconv.FormatFloat(v, 'f', decimals, 64) }

// handleGetDevices lists devices. Query: kind, activation, rule, q, sort,
// limit, offset. With format=csv every matching device is returned.
func (a *API) handleGetDevices(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	query := analysis.DeviceQuery{
		Kind:       q.Get("kind"),
		Activation: q.Get("activation"),
		Rule:       q.Get("rule"),
		Search:     q.Get("q"),
		Sort:       q.Get("sort"),
		Limit:      queryLimit(r),
		Offset:     queryInt(r, "offset", 0, 0),
	}
	if q.Get("format") == "csv" {
		query.Limit, query.Offset = 0, 0
		devices, _ := a.analyzer.Query(query)
		cw := csvHeaders(w, csvName("devices", query.Kind, query.Activation, query.Rule))
		cw.Write([]string{"id", "kind", "activation", "dev_eui", "join_eui", "dev_addr", "first_seen", "last_seen",
			"packets", "duplicates", "channels_used", "top_channel_share", "avg_rssi", "avg_snr", "airtime_ms",
			"joins", "distinct_nonces", "nonce_reuse", "median_join_gap_s",
			"fcnt_first", "fcnt_last", "fcnt_went_backwards", "fcnt_restarts", "findings"})
		for _, d := range devices {
			row := []string{d.ID, d.Kind, d.Activation, d.DevEUI, d.JoinEUI, d.DevAddr, csvTime(d.FirstSeen), csvTime(d.LastSeen),
				strconv.Itoa(d.Packets), strconv.Itoa(d.Duplicates), strconv.Itoa(d.ChannelsUsed),
				csvFloat(d.TopChannelShare, 3), csvFloat(d.AvgRSSI, 1), csvFloat(d.AvgSNR, 1), csvFloat(d.AirtimeMs, 3)}
			if d.Kind == analysis.KindOTAA {
				row = append(row, strconv.Itoa(d.Joins), strconv.Itoa(d.DistinctNonces), strconv.Itoa(d.NonceReuse),
					csvFloat(d.MedianJoinGapS, 1), "", "", "", "")
			} else {
				row = append(row, "", "", "", "", strconv.Itoa(int(d.FCntFirst)), strconv.Itoa(int(d.FCntLast)),
					strconv.Itoa(d.FCntResets), strconv.Itoa(d.FCntRestarts))
			}
			cw.Write(append(row, strings.Join(d.FindingRules, " ")))
		}
		cw.Flush()
		return
	}
	devices, total := a.analyzer.Query(query)
	a.respondJSON(w, http.StatusOK, map[string]interface{}{
		"devices": devices,
		"total":   total,
	})
}

func (a *API) handleGetDevice(w http.ResponseWriter, r *http.Request) {
	d, ok := a.analyzer.Device(mux.Vars(r)["id"])
	if !ok {
		a.respondError(w, http.StatusNotFound, "device not found")
		return
	}
	a.respondJSON(w, http.StatusOK, d)
}

var packetCSVHeader = []string{"event_id", "timestamp", "frequency_hz", "channel", "sub_band", "bandwidth_hz", "spreading_factor",
	"coding_rate", "data_rate", "rssi", "snr", "crc", "mtype", "counter", "fport", "size", "airtime_ms", "payload_hex"}

// packetCSVRow renders one packet for a CSV export. The LoRaWAN columns
// (mtype, counter, fport) are left empty for a frame that is not LoRaWAN.
func packetCSVRow(p *core.PacketEvent) []string {
	channel, subBand, dataRate, crc := "", "", "", "none"
	if ch, ok := analysis.US915UplinkChannel(p.FrequencyHz, p.BandwidthHz); ok {
		channel, subBand = strconv.Itoa(ch), strconv.Itoa(analysis.SubBand(ch))
	}
	if dr := analysis.UplinkDataRate(p.SpreadingFactor, p.BandwidthHz); dr >= 0 {
		dataRate = strconv.Itoa(dr)
	}
	switch p.Status {
	case core.StatusCRCOk:
		crc = "ok"
	case core.StatusCRCCError:
		crc = "bad"
	}
	mtype, counter, fport := "", "", ""
	if _, other := analysis.OtherTrafficID(p); !other {
		if f, err := lorawan.Parse(p.RawPayload); err == nil && f != nil {
			mtype = f.MType.String()
			switch {
			case f.MType == lorawan.MTypeJoinRequest:
				counter = strconv.Itoa(int(f.DevNonce))
			case f.MType.IsData():
				counter = strconv.Itoa(int(f.FCnt))
				if f.FPort != nil {
					fport = strconv.Itoa(int(*f.FPort))
				}
			}
		}
	}
	airtime := float64(analysis.TimeOnAir(p.SpreadingFactor, p.BandwidthHz, p.CodingRate, len(p.RawPayload))) / float64(time.Millisecond)
	return []string{string(p.EventID), csvTime(p.Timestamp), strconv.FormatUint(p.FrequencyHz, 10), channel, subBand,
		strconv.FormatUint(uint64(p.BandwidthHz), 10), strconv.Itoa(p.SpreadingFactor), p.CodingRate, dataRate,
		strconv.Itoa(p.RSSI), csvFloat(p.SNR, 1), crc, mtype, counter, fport,
		strconv.Itoa(len(p.RawPayload)), csvFloat(airtime, 3), hex.EncodeToString(p.RawPayload)}
}

// handleGetOtherGroups lists the groups of traffic that is not LoRaWAN,
// largest first. Query: format=csv.
func (a *API) handleGetOtherGroups(w http.ResponseWriter, r *http.Request) {
	groups := a.analyzer.OtherGroups()
	if r.URL.Query().Get("format") == "csv" {
		cw := csvHeaders(w, csvName("other-traffic"))
		cw.Write([]string{"id", "kind", "label", "spreading_factor", "bandwidth_hz", "coding_rate", "packets", "distinct_payloads",
			"first_seen", "last_seen", "channels_used", "min_length", "max_length", "avg_rssi", "avg_snr", "airtime_ms",
			"packets_over_400ms", "median_gap_s", "example_text", "example_hex", "why_not_lorawan"})
		for _, g := range groups {
			cw.Write([]string{g.ID, g.Kind, g.Label, strconv.Itoa(g.SF), strconv.FormatUint(uint64(g.BW), 10), g.CodingRate,
				strconv.Itoa(g.Packets), strconv.Itoa(g.DistinctPayloads), csvTime(g.FirstSeen), csvTime(g.LastSeen),
				strconv.Itoa(g.ChannelsUsed), strconv.Itoa(g.MinLength), strconv.Itoa(g.MaxLength),
				csvFloat(g.AvgRSSI, 1), csvFloat(g.AvgSNR, 1), csvFloat(g.AirtimeMs, 3), strconv.Itoa(g.Over400ms),
				csvFloat(g.MedianGapS, 1), g.ExampleText, g.ExampleHex, strings.Join(g.Reasons, "; ")})
		}
		cw.Flush()
		return
	}
	a.respondJSON(w, http.StatusOK, map[string]interface{}{
		"groups": groups,
		"total":  len(groups),
	})
}

func (a *API) handleGetOtherGroup(w http.ResponseWriter, r *http.Request) {
	g, ok := a.analyzer.OtherGroup(mux.Vars(r)["id"])
	if !ok {
		a.respondError(w, http.StatusNotFound, "group not found")
		return
	}
	a.respondJSON(w, http.StatusOK, g)
}

// handleGetOtherPackets returns every stored packet of one group as CSV,
// oldest first. The group is not a database column, so the packets with its
// modulation are read and classified again.
func (a *API) handleGetOtherPackets(w http.ResponseWriter, r *http.Request) {
	id := mux.Vars(r)["id"]
	g, ok := a.analyzer.OtherGroup(id)
	if !ok {
		a.respondError(w, http.StatusNotFound, "group not found")
		return
	}
	if a.store == nil {
		a.respondError(w, http.StatusServiceUnavailable, "store is not available")
		return
	}
	cw := csvHeaders(w, csvName("packets", id))
	cw.Write(append(append([]string{}, packetCSVHeader...), "text"))
	a.store.ForEachPacketByRadio(r.Context(), g.SF, g.BW, g.CodingRate, func(p *core.PacketEvent) error {
		if got, _ := analysis.OtherTrafficID(p); got != id {
			return nil
		}
		text := ""
		if g.Kind == analysis.OtherText {
			text = analysis.EscapeText(p.RawPayload)
		}
		return cw.Write(append(packetCSVRow(p), text))
	})
	cw.Flush()
}

// handleGetDevicePackets returns every stored packet of one device as CSV,
// oldest first, with the full payload in hex.
func (a *API) handleGetDevicePackets(w http.ResponseWriter, r *http.Request) {
	id := mux.Vars(r)["id"]
	d, ok := a.analyzer.Device(id)
	if !ok {
		a.respondError(w, http.StatusNotFound, "device not found")
		return
	}
	if a.store == nil {
		a.respondError(w, http.StatusServiceUnavailable, "store is not available")
		return
	}
	cw := csvHeaders(w, csvName("packets", id))
	cw.Write(packetCSVHeader)
	a.store.ForEachDevicePacket(r.Context(), d.DevEUI, d.DevAddr, func(p *core.PacketEvent) error {
		return cw.Write(packetCSVRow(p))
	})
	cw.Flush()
}

// handleGetFindings lists findings. Query: rule, category, device, limit,
// offset, format=csv.
func (a *API) handleGetFindings(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	rule, category, device := q.Get("rule"), q.Get("category"), q.Get("device")
	all := a.analyzer.Findings()
	findings := all[:0]
	for _, f := range all {
		if (rule == "" || f.Rule == rule) && (category == "" || f.Category == category) && (device == "" || f.DeviceID == device) {
			findings = append(findings, f)
		}
	}
	total := len(findings)

	if q.Get("format") == "csv" {
		cw := csvHeaders(w, csvName("findings", rule, category, device))
		cw.Write([]string{"rule", "category", "title", "device_id", "count", "first_seen", "last_seen", "detail", "references", "evidence_packets"})
		for _, f := range findings {
			cw.Write([]string{
				f.Rule, f.Category, f.Title, f.DeviceID, strconv.Itoa(f.Count),
				f.FirstSeen.UTC().Format(time.RFC3339), f.LastSeen.UTC().Format(time.RFC3339),
				f.Detail, strings.Join(f.References, "; "), strings.Join(f.Evidence, " "),
			})
		}
		cw.Flush()
		return
	}

	offset := queryInt(r, "offset", 0, 0)
	if offset > total {
		offset = total
	}
	findings = findings[offset:]
	if limit := queryLimit(r); limit < len(findings) {
		findings = findings[:limit]
	}
	a.respondJSON(w, http.StatusOK, map[string]interface{}{
		"findings": findings,
		"total":    total,
	})
}

func (a *API) handleGetOverview(w http.ResponseWriter, r *http.Request) {
	a.respondJSON(w, http.StatusOK, a.analyzer.Overview())
}

// handleDecodePacket returns one packet with its full hex, its LoRaWAN
// fields and the radio facts derived from it.
func (a *API) handleDecodePacket(w http.ResponseWriter, r *http.Request) {
	if a.store == nil {
		a.respondError(w, http.StatusServiceUnavailable, "store is not available")
		return
	}
	p, err := a.store.GetPacket(r.Context(), mux.Vars(r)["id"])
	if err != nil {
		a.respondError(w, http.StatusNotFound, "packet not found")
		return
	}

	out := map[string]interface{}{
		"event_id":         p.EventID,
		"timestamp":        p.Timestamp,
		"frequency_hz":     p.FrequencyHz,
		"bandwidth_hz":     p.BandwidthHz,
		"spreading_factor": p.SpreadingFactor,
		"coding_rate":      p.CodingRate,
		"rssi":             p.RSSI,
		"snr":              p.SNR,
		"hex":              hex.EncodeToString(p.RawPayload),
		"size":             len(p.RawPayload),
		"fields":           lorawan.Fields(p.RawPayload),
		"airtime_ms":       float64(analysis.TimeOnAir(p.SpreadingFactor, p.BandwidthHz, p.CodingRate, len(p.RawPayload))) / float64(time.Millisecond),
		"channel":          nil,
		"sub_band":         nil,
		"data_rate":        nil,
		"device_id":        "",
		"not_lorawan":      []string{},
		"other_id":         "",
	}
	switch p.Status {
	case core.StatusCRCOk:
		out["crc"] = "ok"
	case core.StatusCRCCError:
		out["crc"] = "bad"
	default:
		out["crc"] = "none"
	}
	if ch, ok := analysis.US915UplinkChannel(p.FrequencyHz, p.BandwidthHz); ok {
		out["channel"] = ch
		out["sub_band"] = analysis.SubBand(ch)
	}
	if dr := analysis.UplinkDataRate(p.SpreadingFactor, p.BandwidthHz); dr >= 0 {
		out["data_rate"] = dr
		if max, ok := analysis.MaxMACPayload(dr); ok {
			out["max_mac_payload"] = max
		}
	}
	otherID, other := analysis.OtherTrafficID(p)
	if other {
		out["not_lorawan"] = analysis.NotLoRaWANReasons(p)
		if a.analyzer != nil && p.Status == core.StatusCRCOk {
			if _, ok := a.analyzer.OtherGroup(otherID); ok {
				out["other_id"] = otherID
			}
		}
	}
	if a.analyzer != nil && p.Status == core.StatusCRCOk && !other {
		if f, err := lorawan.Parse(p.RawPayload); err == nil && f != nil {
			id := ""
			switch {
			case f.MType == lorawan.MTypeJoinRequest:
				id = "eui-" + f.DevEUI
			case f.MType.IsData():
				id = "addr-" + f.DevAddr
			}
			if _, ok := a.analyzer.Device(id); ok {
				out["device_id"] = id
			}
		}
	}
	a.respondJSON(w, http.StatusOK, out)
}
