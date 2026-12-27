package api

import (
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/electroniccats/chirpcat/internal/analysis"
	"github.com/electroniccats/chirpcat/internal/config"
	"github.com/electroniccats/chirpcat/internal/core"
	"github.com/electroniccats/chirpcat/internal/store"
)

const (
	// Join-Request from the lora-packet tests: DevEUI 3331383274356905.
	testJoinHex = "0039363463336913aa05693574323831338ef1c1d5ec6c"
	testJoinEUI = "3331383274356905"
)

// newAnalysisAPI returns an API with a real store and analyzer holding one
// Join-Request sent at SF7, which breaks the DR0 join rule.
func newAnalysisAPI(t *testing.T) (*API, *core.PacketEvent) {
	t.Helper()
	db, err := store.New(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	raw, _ := hex.DecodeString(testJoinHex)
	e := &core.PacketEvent{
		Timestamp:       time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		GatewayID:       "gw",
		BackendType:     core.BackendSemtechHAL,
		FrequencyHz:     903900000,
		BandwidthHz:     125000,
		SpreadingFactor: 7,
		CodingRate:      "4/5",
		RSSI:            -80,
		SNR:             7.5,
		Status:          core.StatusCRCOk,
		RawPayload:      raw,
	}
	if err := db.InsertPacket(e); err != nil {
		t.Fatal(err)
	}
	an := analysis.New()
	an.Observe(e)

	a := NewAPI(&config.Config{}, db, nil, nil)
	a.SetAnalyzer(an)
	a.setupRoutes()
	return a, e
}

func get(t *testing.T, a *API, path string, into interface{}) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	if into != nil {
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: status %d: %s", path, rec.Code, rec.Body.String())
		}
		if err := json.Unmarshal(rec.Body.Bytes(), into); err != nil {
			t.Fatalf("GET %s: %v: %s", path, err, rec.Body.String())
		}
	}
	return rec
}

func TestDevicesEndpointListsAndFilters(t *testing.T) {
	a, _ := newAnalysisAPI(t)

	var list struct {
		Devices []analysis.DeviceSummary `json:"devices"`
		Total   int                      `json:"total"`
	}
	get(t, a, "/api/v1/devices", &list)
	if list.Total != 1 || len(list.Devices) != 1 || list.Devices[0].DevEUI != testJoinEUI {
		t.Fatalf("devices = %+v", list)
	}
	if got := list.Devices[0].FindingRules; len(got) != 1 || got[0] != analysis.RuleJoinDataRate {
		t.Errorf("finding rules = %v", got)
	}

	get(t, a, "/api/v1/devices?kind=session", &list)
	if list.Total != 0 || len(list.Devices) != 0 {
		t.Errorf("kind=session: %+v", list)
	}
	get(t, a, "/api/v1/devices?q=743569&rule=JOIN_DATARATE&limit=10", &list)
	if list.Total != 1 {
		t.Errorf("search + rule filter: total = %d, want 1", list.Total)
	}
}

func TestDeviceEndpointReturnsDetail(t *testing.T) {
	a, e := newAnalysisAPI(t)

	var d analysis.DeviceDetail
	get(t, a, "/api/v1/devices/eui-"+testJoinEUI, &d)
	if d.Joins != 1 || d.Channels[8] != 1 || len(d.Findings) != 1 {
		t.Errorf("detail = %+v", d)
	}
	if len(d.Recent) != 1 || d.Recent[0].EventID != string(e.EventID) {
		t.Errorf("recent = %+v, want event %s", d.Recent, e.EventID)
	}

	if rec := get(t, a, "/api/v1/devices/eui-0000000000000000", nil); rec.Code != http.StatusNotFound {
		t.Errorf("unknown device: status %d, want 404", rec.Code)
	}
}

func TestFindingsEndpointFiltersAndExportsCSV(t *testing.T) {
	a, e := newAnalysisAPI(t)

	var list struct {
		Findings []analysis.Finding `json:"findings"`
		Total    int                `json:"total"`
	}
	get(t, a, "/api/v1/findings", &list)
	if list.Total != 1 || list.Findings[0].Rule != analysis.RuleJoinDataRate {
		t.Fatalf("findings = %+v", list)
	}
	get(t, a, "/api/v1/findings?category=regulatory", &list)
	if list.Total != 0 {
		t.Errorf("category=regulatory: total = %d, want 0", list.Total)
	}

	rec := get(t, a, "/api/v1/findings?format=csv", nil)
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Errorf("content type = %q", ct)
	}
	rows, err := csv.NewReader(rec.Body).ReadAll()
	if err != nil || len(rows) != 2 {
		t.Fatalf("csv rows = %v, err %v", rows, err)
	}
	line := strings.Join(rows[1], "|")
	for _, want := range []string{analysis.RuleJoinDataRate, "eui-" + testJoinEUI, string(e.EventID), "RP002-1.0.3 2.5.2"} {
		if !strings.Contains(line, want) {
			t.Errorf("csv row %q does not contain %q", line, want)
		}
	}
}

func TestOverviewEndpoint(t *testing.T) {
	a, _ := newAnalysisAPI(t)
	var o analysis.Overview
	get(t, a, "/api/v1/analysis/overview", &o)
	if o.Packets != 1 || o.OTAADevices != 1 || len(o.Rules) == 0 {
		t.Errorf("overview = %+v", o)
	}
}

func TestPacketDecodeEndpoint(t *testing.T) {
	a, e := newAnalysisAPI(t)

	var d struct {
		EventID   string  `json:"event_id"`
		Hex       string  `json:"hex"`
		Size      int     `json:"size"`
		Channel   *int    `json:"channel"`
		SubBand   *int    `json:"sub_band"`
		DataRate  *int    `json:"data_rate"`
		AirtimeMs float64 `json:"airtime_ms"`
		CRC       string  `json:"crc"`
		DeviceID  string  `json:"device_id"`
		Fields    []struct {
			Name  string `json:"name"`
			Hex   string `json:"hex"`
			Value string `json:"value"`
		} `json:"fields"`
	}
	get(t, a, "/api/v1/packets/"+string(e.EventID)+"/decode", &d)
	if d.Hex != testJoinHex || d.Size != 23 || d.CRC != "ok" {
		t.Errorf("hex=%s size=%d crc=%s", d.Hex, d.Size, d.CRC)
	}
	if d.Channel == nil || *d.Channel != 8 || d.SubBand == nil || *d.SubBand != 2 || d.DataRate == nil || *d.DataRate != 3 {
		t.Errorf("channel=%v sub_band=%v data_rate=%v", d.Channel, d.SubBand, d.DataRate)
	}
	if d.AirtimeMs < 61.6 || d.AirtimeMs > 61.8 {
		t.Errorf("airtime = %.3f ms, want 61.696", d.AirtimeMs)
	}
	if d.DeviceID != "eui-"+testJoinEUI {
		t.Errorf("device id = %q", d.DeviceID)
	}
	if len(d.Fields) != 5 || d.Fields[2].Name != "DevEUI" || d.Fields[2].Value != testJoinEUI {
		t.Errorf("fields = %+v", d.Fields)
	}

	if rec := get(t, a, "/api/v1/packets/nope/decode", nil); rec.Code != http.StatusNotFound {
		t.Errorf("unknown packet: status %d, want 404", rec.Code)
	}
}

func TestAnalysisEndpointsWithoutAnAnalyzer(t *testing.T) {
	a := NewAPI(&config.Config{}, nil, nil, nil)
	a.setupRoutes()
	if rec := get(t, a, "/api/v1/devices", nil); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("status %d, want 503", rec.Code)
	}
}

func TestDevicesLimitZeroUsesTheDefault(t *testing.T) {
	a, _ := newAnalysisAPI(t)
	if got := queryLimit(httptest.NewRequest("GET", "/x?limit=0", nil)); got != 100 {
		t.Errorf("limit=0 -> %d, want the default 100", got)
	}
	if got := queryLimit(httptest.NewRequest("GET", "/x?limit=5000", nil)); got != 1000 {
		t.Errorf("limit=5000 -> %d, want the cap 1000", got)
	}
	if got := queryLimit(httptest.NewRequest("GET", "/x?limit=7", nil)); got != 7 {
		t.Errorf("limit=7 -> %d", got)
	}
	_ = a
}

func csvRows(t *testing.T, a *API, path string) [][]string {
	t.Helper()
	rec := get(t, a, path, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: status %d: %s", path, rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Fatalf("GET %s: content type %q", path, ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, "attachment") || !strings.Contains(cd, ".csv") {
		t.Errorf("GET %s: content disposition %q", path, cd)
	}
	rows, err := csv.NewReader(rec.Body).ReadAll()
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	return rows
}

func column(t *testing.T, rows [][]string, name string) int {
	t.Helper()
	for i, h := range rows[0] {
		if h == name {
			return i
		}
	}
	t.Fatalf("no column %q in %v", name, rows[0])
	return -1
}

// addSession stores and analyses n data frames of one DevAddr.
func addSession(t *testing.T, a *API, devAddr string, n int) {
	t.Helper()
	addr, _ := hex.DecodeString(devAddr)
	for i := 0; i < n; i++ {
		raw := []byte{0x40, addr[3], addr[2], addr[1], addr[0], 0x00, byte(i), 0x00, 0x01, 0xaa, 0xbb, 0x01, 0x02, 0x03, 0x04}
		e := &core.PacketEvent{
			Timestamp: time.Date(2026, 12, 2, 0, i, 0, 0, time.UTC), GatewayID: "gw",
			BackendType: core.BackendSemtechHAL, FrequencyHz: uint64(903900000 + 200000*(i%8)), BandwidthHz: 125000,
			SpreadingFactor: 7, CodingRate: "4/5", RSSI: -70, SNR: 9, Status: core.StatusCRCOk,
			RawPayload: raw, LoRaWANMType: "UnconfirmedDataUp", LoRaWANDevAddr: devAddr, LoRaWANFCnt: uint16(i),
		}
		if err := a.store.InsertPacket(e); err != nil {
			t.Fatal(err)
		}
		a.analyzer.Observe(e)
	}
}

func TestDevicesCSVExportsEveryMatchingDevice(t *testing.T) {
	a, _ := newAnalysisAPI(t)
	for i := 0; i < 120; i++ { // more than one page
		addSession(t, a, fmt.Sprintf("2601%04x", i), 1)
	}

	rows := csvRows(t, a, "/api/v1/devices?format=csv")
	if len(rows) != 1+121 {
		t.Fatalf("rows = %d, want a header and 121 devices", len(rows))
	}
	for _, name := range []string{"id", "kind", "activation", "dev_eui", "dev_addr", "first_seen", "last_seen", "packets", "channels_used", "airtime_ms", "fcnt_first", "fcnt_last", "findings"} {
		column(t, rows, name)
	}

	rows = csvRows(t, a, "/api/v1/devices?format=csv&kind=otaa&limit=1")
	if len(rows) != 2 {
		t.Fatalf("kind=otaa: rows = %d, want a header and 1 device", len(rows))
	}
	if got := rows[1][column(t, rows, "dev_eui")]; got != testJoinEUI {
		t.Errorf("dev_eui = %q", got)
	}
	if got := rows[1][column(t, rows, "activation")]; got != analysis.ActivationOTAA {
		t.Errorf("activation = %q", got)
	}
	if got := rows[1][column(t, rows, "findings")]; got != analysis.RuleJoinDataRate {
		t.Errorf("findings = %q", got)
	}
}

func TestDevicePacketsCSV(t *testing.T) {
	a, _ := newAnalysisAPI(t)
	addSession(t, a, "26011bda", 3)
	addSession(t, a, "26011bdb", 2)

	rows := csvRows(t, a, "/api/v1/devices/addr-26011bda/packets")
	if len(rows) != 1+3 {
		t.Fatalf("rows = %d, want a header and 3 packets", len(rows))
	}
	want := map[string]string{
		"timestamp": "2026-12-02T00:01:00Z", "frequency_hz": "904100000", "channel": "9", "sub_band": "2",
		"spreading_factor": "7", "bandwidth_hz": "125000", "data_rate": "3", "crc": "ok",
		"mtype": "UnconfirmedDataUp", "counter": "1", "size": "15", "payload_hex": "40da1b01260001000" + "1aabb01020304",
	}
	for name, value := range want {
		if got := rows[2][column(t, rows, name)]; got != value {
			t.Errorf("second packet, %s = %q, want %q", name, got, value)
		}
	}
	if got := rows[2][column(t, rows, "airtime_ms")]; got != "46.336" {
		t.Errorf("airtime_ms = %q, want 46.336 (15 bytes at SF7/125 kHz)", got)
	}

	if rec := get(t, a, "/api/v1/devices/addr-ffffffff/packets", nil); rec.Code != http.StatusNotFound {
		t.Errorf("unknown device: status %d, want 404", rec.Code)
	}
}

func TestFindingsCSVIsNamedAfterItsFilter(t *testing.T) {
	a, _ := newAnalysisAPI(t)
	rec := get(t, a, "/api/v1/findings?format=csv&rule=JOIN_DATARATE", nil)
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, "chirpcat-findings-JOIN_DATARATE.csv") {
		t.Errorf("content disposition = %q", cd)
	}
	rec = get(t, a, `/api/v1/findings?format=csv&rule=x"%0d%0ay`, nil)
	if cd := rec.Header().Get("Content-Disposition"); strings.ContainsAny(cd[len(`attachment; filename="`):len(cd)-1], "\"\r\n") {
		t.Errorf("file name is not sanitised: %q", cd)
	}
}

// addRaw stores and analyses one frame with a valid CRC.
func addRaw(t *testing.T, a *API, minute, sf int, codingRate string, payload []byte) *core.PacketEvent {
	t.Helper()
	e := &core.PacketEvent{
		Timestamp: time.Date(2026, 12, 3, 0, minute, 0, 0, time.UTC), GatewayID: "gw",
		BackendType: core.BackendSemtechHAL, FrequencyHz: 903900000, BandwidthHz: 125000,
		SpreadingFactor: sf, CodingRate: codingRate, RSSI: -70, SNR: 9, Status: core.StatusCRCOk,
		RawPayload: payload,
	}
	if err := a.store.InsertPacket(e); err != nil {
		t.Fatal(err)
	}
	a.analyzer.Observe(e)
	return e
}

func TestOtherTrafficEndpoints(t *testing.T) {
	a, _ := newAnalysisAPI(t)
	for i := 0; i < 3; i++ {
		addRaw(t, a, i, 7, "4/5", []byte("hola"))
	}
	addRaw(t, a, 5, 7, "4/5", []byte("TX 40DEADBEEF"))
	addRaw(t, a, 6, 10, "4/7", []byte{0xe0, 0x48, 0x02, 0x00})

	var list struct {
		Groups []analysis.OtherSummary `json:"groups"`
		Total  int                     `json:"total"`
	}
	get(t, a, "/api/v1/other", &list)
	if list.Total != 3 || len(list.Groups) != 3 || list.Groups[0].Label != `text "hola"` || list.Groups[0].Packets != 3 {
		t.Fatalf("groups = %+v", list)
	}
	id := list.Groups[0].ID

	var detail analysis.OtherDetail
	get(t, a, "/api/v1/other/"+id, &detail)
	if detail.Packets != 3 || len(detail.Texts) != 1 || detail.Texts[0] != "hola" || len(detail.Recent) != 3 {
		t.Errorf("detail = %+v", detail)
	}
	if rec := get(t, a, "/api/v1/other/txt-nothing-sf7-bw125-cr45", nil); rec.Code != http.StatusNotFound {
		t.Errorf("unknown group: status %d, want 404", rec.Code)
	}

	rows := csvRows(t, a, "/api/v1/other?format=csv")
	if len(rows) != 1+3 {
		t.Fatalf("list csv rows = %d, want a header and 3 groups", len(rows))
	}
	for name, want := range map[string]string{"id": id, "kind": "text", "packets": "3", "distinct_payloads": "1", "example_text": "hola", "example_hex": "686f6c61"} {
		if got := rows[1][column(t, rows, name)]; got != want {
			t.Errorf("list csv, %s = %q, want %q", name, got, want)
		}
	}

	rows = csvRows(t, a, "/api/v1/other/"+id+"/packets")
	if len(rows) != 1+3 {
		t.Fatalf("packets csv rows = %d, want a header and the 3 hola packets", len(rows))
	}
	for _, r := range rows[1:] {
		if got := r[column(t, rows, "payload_hex")]; got != "686f6c61" {
			t.Errorf("packets csv holds a packet of another group: %s", got)
		}
	}
	if got := rows[1][column(t, rows, "text")]; got != "hola" {
		t.Errorf("packets csv text = %q, want hola", got)
	}
}

func TestPacketDecodeSaysWhenAFrameIsNotLoRaWAN(t *testing.T) {
	a, join := newAnalysisAPI(t)
	text := addRaw(t, a, 1, 7, "4/5", []byte("TX 40DEADBEEF"))

	var out struct {
		NotLoRaWAN []string `json:"not_lorawan"`
		OtherID    string   `json:"other_id"`
		DeviceID   string   `json:"device_id"`
	}
	get(t, a, "/api/v1/packets/"+string(text.EventID)+"/decode", &out)
	if len(out.NotLoRaWAN) == 0 || out.OtherID == "" || out.DeviceID != "" {
		t.Errorf("text frame: %+v, want reasons, a group id and no device", out)
	}
	if _, ok := a.analyzer.OtherGroup(out.OtherID); !ok {
		t.Errorf("other_id %q is not a known group", out.OtherID)
	}

	out.NotLoRaWAN, out.OtherID = []string{"stale"}, "stale"
	get(t, a, "/api/v1/packets/"+string(join.EventID)+"/decode", &out)
	if len(out.NotLoRaWAN) != 0 || out.OtherID != "" || out.DeviceID == "" {
		t.Errorf("join-request: %+v, want no reasons, no group and a device", out)
	}
}
