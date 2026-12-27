package ui

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/electroniccats/chirpcat/internal/config"
	"github.com/electroniccats/chirpcat/internal/store"
)

func TestNew(t *testing.T) {
	cfg := &config.Config{
		API: config.APIConfig{
			ListenAddress: "127.0.0.1:18080",
		},
	}

	ui := New(cfg, nil)
	if ui == nil {
		t.Fatal("expected UI instance, got nil")
	}
}

// newTestUI returns a UI with its routes set up, backed by a real, empty
// SQLite store in a temporary directory.
func newTestUI(t *testing.T) *UI {
	t.Helper()

	db, err := store.New(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	u := New(&config.Config{}, db)
	u.setupRoutes()
	return u
}

var pageDataRe = regexp.MustCompile(`const pageData = (.*);\n`)

// embeddedPageData fetches a page and returns the data object that the page
// hands to App.render() in static/js/app.js.
func embeddedPageData(t *testing.T, u *UI, path string) map[string]json.RawMessage {
	t.Helper()

	rec := httptest.NewRecorder()
	u.router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: status %d", path, rec.Code)
	}

	m := pageDataRe.FindStringSubmatch(rec.Body.String())
	if m == nil {
		t.Fatalf("GET %s: no pageData found in page", path)
	}

	var data map[string]json.RawMessage
	if err := json.Unmarshal([]byte(m[1]), &data); err != nil {
		t.Fatalf("GET %s: pageData is not a JSON object: %v", path, err)
	}
	return data
}

// The templates in static/js/app.js read lowercase keys (data.packets,
// data.targets, data.workers, data.tasks, data.stats), the same keys the REST
// API uses. A page that embeds its data under any other key renders an empty
// table until the first poll replaces it.
func TestPagesEmbedDataUnderKeysTheClientReads(t *testing.T) {
	u := newTestUI(t)

	pages := []struct {
		path string
		key  string
	}{
		{"/packets", "packets"},
		{"/workers", "workers"},
		{"/tasks", "tasks"},
		{"/status", "stats"},
	}

	for _, p := range pages {
		data := embeddedPageData(t, u, p.path)
		if _, ok := data[p.key]; !ok {
			keys := make([]string, 0, len(data))
			for k := range data {
				keys = append(keys, k)
			}
			t.Errorf("GET %s: pageData has no %q key (app.js reads data.%s); keys present: %v",
				p.path, p.key, p.key, keys)
		}
	}
}

// The dashboard stat cards are filled only by SSE "stats" events, so the first
// one must be sent when the client connects, not after the first ticker period.
func TestSSESendsStatsImmediatelyOnConnect(t *testing.T) {
	u := newTestUI(t)
	srv := httptest.NewServer(u.router)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/events", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET /events: %v", err)
	}
	defer resp.Body.Close()

	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		if strings.HasPrefix(sc.Text(), "event: stats") {
			return
		}
	}
	t.Fatalf("no stats event within 1s of connecting (scan error: %v)", sc.Err())
}

func TestDevicePagesRenderTheirClientPage(t *testing.T) {
	u := newTestUI(t)

	for path, page := range map[string]string{
		"/devices":                      "devices",
		"/devices/eui-0004a30b001a2b3c": "device",
		"/findings":                     "findings",
	} {
		rec := httptest.NewRecorder()
		u.router.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s: status %d", path, rec.Code)
			continue
		}
		body := rec.Body.String()
		if !strings.Contains(body, "App.render('"+page+"'") {
			t.Errorf("GET %s: page does not render %q", path, page)
		}
		if !strings.Contains(body, `src="/static/js/analysis.js"`) {
			t.Errorf("GET %s: analysis.js is not loaded", path)
		}
	}

	data := embeddedPageData(t, u, "/devices/eui-0004a30b001a2b3c")
	if got := string(data["id"]); got != `"eui-0004a30b001a2b3c"` {
		t.Errorf("device page id = %s", got)
	}
}

func TestNavigationOffersDevicesAndFindingsInsteadOfTargets(t *testing.T) {
	u := newTestUI(t)
	rec := httptest.NewRecorder()
	u.router.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	body := rec.Body.String()
	for _, want := range []string{`href="/devices"`, `href="/findings"`} {
		if !strings.Contains(body, want) {
			t.Errorf("navigation has no %s link", want)
		}
	}
	if strings.Contains(body, `href="/targets"`) {
		t.Error("navigation still links to /targets")
	}
}

func TestTargetsPageRedirectsToDevices(t *testing.T) {
	u := newTestUI(t)
	rec := httptest.NewRecorder()
	u.router.ServeHTTP(rec, httptest.NewRequest("GET", "/targets", nil))
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/devices" {
		t.Errorf("GET /targets: status %d, Location %q; want 302 to /devices", rec.Code, rec.Header().Get("Location"))
	}
}

func TestAnalysisScriptIsServed(t *testing.T) {
	u := newTestUI(t)
	rec := httptest.NewRecorder()
	u.router.ServeHTTP(rec, httptest.NewRequest("GET", "/static/js/analysis.js", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "devicesTemplate") {
		t.Errorf("GET /static/js/analysis.js: status %d, %d bytes", rec.Code, rec.Body.Len())
	}
}

func TestOtherTrafficPagesRenderTheirClientPage(t *testing.T) {
	u := newTestUI(t)
	for path, page := range map[string]string{
		"/other":                         "other",
		"/other/txt-hola-sf7-bw125-cr45": "othergroup",
	} {
		rec := httptest.NewRecorder()
		u.router.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s: status %d", path, rec.Code)
			continue
		}
		if !strings.Contains(rec.Body.String(), "App.render('"+page+"'") {
			t.Errorf("GET %s: page does not render %q", path, page)
		}
	}
	data := embeddedPageData(t, u, "/other/txt-hola-sf7-bw125-cr45")
	if got := string(data["id"]); got != `"txt-hola-sf7-bw125-cr45"` {
		t.Errorf("group page id = %s", got)
	}

	rec := httptest.NewRecorder()
	u.router.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if !strings.Contains(rec.Body.String(), `href="/other"`) {
		t.Error("navigation has no /other link")
	}
}

func TestDashboardShowsDevicesAndFindingsInsteadOfTargets(t *testing.T) {
	u := newTestUI(t)
	rec := httptest.NewRecorder()
	u.router.ServeHTTP(rec, httptest.NewRequest("GET", "/static/js/app.js", nil))
	body := rec.Body.String()
	for _, gone := range []string{"Active Targets", "Top Targets", `href="/targets"`, "Targets will appear here"} {
		if strings.Contains(body, gone) {
			t.Errorf("dashboard script still contains %q", gone)
		}
	}
	for _, want := range []string{`id="stat-devices"`, `id="dash-findings"`, `href="/findings"`} {
		if !strings.Contains(body, want) {
			t.Errorf("dashboard script has no %s", want)
		}
	}
}
