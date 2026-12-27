package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/electroniccats/chirpcat/internal/config"
	"github.com/electroniccats/chirpcat/internal/core"
	"github.com/electroniccats/chirpcat/internal/gateway"
)

// fakeRadio stands in for the semtech-hal backend: it remembers the sub-band
// it was told to stay on and reports it in its status.
type fakeRadio struct {
	fixed int
}

func (f *fakeRadio) Name() string { return "semtech-hal" }
func (f *fakeRadio) Start(ctx context.Context, ch chan<- *core.PacketEvent) error {
	return nil
}
func (f *fakeRadio) Stop(ctx context.Context) error { return nil }
func (f *fakeRadio) Status() gateway.BackendStatus {
	return gateway.BackendStatus{
		Name:    "semtech-hal",
		Running: true,
		BackendSpecific: map[string]interface{}{
			"sweep_enabled":   f.fixed == 0,
			"fixed_subband":   f.fixed,
			"current_subband": 3,
			"locked_band":     0,
			"band_hits":       []int{0, 0, 0, 0, 0, 0, 0, 0},
		},
	}
}
func (f *fakeRadio) SetFixedSubBand(subBand int) error {
	f.fixed = subBand
	return nil
}

func newSweepAPI(t *testing.T) (*API, *fakeRadio) {
	t.Helper()
	radio := &fakeRadio{}
	mgr := gateway.NewManager()
	mgr.Register(radio)
	if err := mgr.StartAll(context.Background(), make(chan *core.PacketEvent, 1)); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{}
	cfg.Gateway.Backend = "semtech-hal"
	cfg.Gateway.SemtechHAL.Sweep.Enabled = true
	a := NewAPI(cfg, nil, mgr, nil)
	a.setupRoutes()
	return a, radio
}

func sweepRequest(t *testing.T, a *API, method, body string) (int, map[string]interface{}) {
	t.Helper()
	req := httptest.NewRequest(method, "/api/v1/sweep", strings.NewReader(body))
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	var out map[string]interface{}
	json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestSweep_PostFixesTheRadioOnOneSubBand(t *testing.T) {
	a, radio := newSweepAPI(t)

	code, _ := sweepRequest(t, a, http.MethodPost, `{"fixed_sub_band": 8}`)
	if code != http.StatusOK {
		t.Fatalf("POST status = %d, want 200", code)
	}
	if radio.fixed != 8 {
		t.Fatalf("radio was told sub-band %d, want 8", radio.fixed)
	}

	_, got := sweepRequest(t, a, http.MethodGet, "")
	if got["mode"] != "fixed:SB8" {
		t.Errorf("mode = %v, want fixed:SB8", got["mode"])
	}
	if got["fixed_sub_band"] != float64(8) {
		t.Errorf("fixed_sub_band = %v, want 8", got["fixed_sub_band"])
	}
	if got["enabled"] != false {
		t.Errorf("enabled = %v, want false while fixed", got["enabled"])
	}
}

func TestSweep_PostZeroResumesTheSweep(t *testing.T) {
	a, radio := newSweepAPI(t)
	radio.fixed = 8

	code, _ := sweepRequest(t, a, http.MethodPost, `{"fixed_sub_band": 0}`)
	if code != http.StatusOK {
		t.Fatalf("POST status = %d, want 200", code)
	}

	_, got := sweepRequest(t, a, http.MethodGet, "")
	if got["mode"] != "sweeping" || got["enabled"] != true {
		t.Errorf("mode = %v, enabled = %v, want sweeping and true", got["mode"], got["enabled"])
	}
}

func TestSweep_PostRejectsASubBandOutsideOneToEight(t *testing.T) {
	a, radio := newSweepAPI(t)

	for _, body := range []string{`{"fixed_sub_band": 9}`, `{"fixed_sub_band": -1}`, `not json`, `{}`} {
		code, _ := sweepRequest(t, a, http.MethodPost, body)
		if code != http.StatusBadRequest {
			t.Errorf("POST %s status = %d, want 400", body, code)
		}
	}
	if radio.fixed != 0 {
		t.Errorf("radio was told sub-band %d by a rejected request", radio.fixed)
	}
}
