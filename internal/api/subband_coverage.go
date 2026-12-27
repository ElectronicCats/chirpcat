package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/electroniccats/chirpcat/internal/core"
)

// subBandCoverage is one sub-band of the coverage report.
type subBandCoverage struct {
	SubBand       int     `json:"sub_band"`
	ListenSeconds float64 `json:"listen_seconds"`
	// Share is this sub-band's part of all the listening time.
	Share   float64 `json:"share"`
	Visits  int     `json:"visits"`
	Packets int     `json:"packets"`
	// PacketsPerHour is packets per hour of listening on this sub-band. It
	// is what makes sub-bands comparable; null when it was never listened to.
	PacketsPerHour *float64 `json:"packets_per_hour"`
}

// packetsPerHour returns the packet rate over the time listened, or false
// when nothing was listened.
func packetsPerHour(l core.SubBandListen) (float64, bool) {
	if l.Listened <= 0 {
		return 0, false
	}
	return float64(l.Packets) / l.Listened.Hours(), true
}

// handleGetCoverage reports how long the radio listened on each sub-band
// and what it heard there. Query: hours (only the last N hours), format=csv
// (the hourly rows instead of the totals).
func (a *API) handleGetCoverage(w http.ResponseWriter, r *http.Request) {
	if a.store == nil {
		a.respondError(w, http.StatusServiceUnavailable, "no store")
		return
	}
	var since time.Time
	if h, err := strconv.Atoi(r.URL.Query().Get("hours")); err == nil && h > 0 {
		since = time.Now().UTC().Add(-time.Duration(h) * time.Hour)
	}

	if r.URL.Query().Get("format") == "csv" {
		hours, err := a.store.SubBandListenHours(r.Context(), since)
		if err != nil {
			a.respondError(w, http.StatusInternalServerError, err.Error())
			return
		}
		cw := csvHeaders(w, csvName("coverage"))
		cw.Write([]string{"hour", "sub_band", "listen_seconds", "visits", "packets", "packets_per_hour"})
		for _, h := range hours {
			rate := ""
			if v, ok := packetsPerHour(h); ok {
				rate = csvFloat(v, 2)
			}
			cw.Write([]string{
				h.Hour.UTC().Format(time.RFC3339), strconv.Itoa(h.SubBand), csvFloat(h.Listened.Seconds(), 1),
				strconv.Itoa(h.Visits), strconv.Itoa(h.Packets), rate,
			})
		}
		cw.Flush()
		return
	}

	totals, first, err := a.store.SubBandListenTotals(r.Context(), since)
	if err != nil {
		a.respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var all time.Duration
	bySB := make(map[int]core.SubBandListen, len(totals))
	for _, t := range totals {
		bySB[t.SubBand] = t
		all += t.Listened
	}
	bands := make([]subBandCoverage, 0, 8)
	for sb := 1; sb <= 8; sb++ {
		t := bySB[sb]
		c := subBandCoverage{SubBand: sb, ListenSeconds: t.Listened.Seconds(), Visits: t.Visits, Packets: t.Packets}
		if all > 0 {
			c.Share = float64(t.Listened) / float64(all)
		}
		if v, ok := packetsPerHour(t); ok {
			c.PacketsPerHour = &v
		}
		bands = append(bands, c)
	}
	out := map[string]interface{}{
		"since":                nil,
		"total_listen_seconds": all.Seconds(),
		"sub_bands":            bands,
	}
	if !first.IsZero() {
		out["since"] = first.UTC().Format(time.RFC3339)
	}
	a.respondJSON(w, http.StatusOK, out)
}
