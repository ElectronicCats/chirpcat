package gateway

import (
	"context"
	"log"
	"time"

	"github.com/electroniccats/chirpcat/internal/core"
)

// ListenReporter is implemented by a backend that changes sub-band and so
// hears each one only part of the time.
type ListenReporter interface {
	// ListenTotals returns, per sub-band, what the backend has listened to
	// and heard since it started.
	ListenTotals() []core.SubBandListen
}

// ListenTotals returns the totals of the running backend that reports them,
// or nil when there is none.
func (m *Manager) ListenTotals() []core.SubBandListen {
	for name, backend := range m.backends {
		if !m.status[name].Running {
			continue
		}
		if r, ok := backend.(ListenReporter); ok {
			return r.ListenTotals()
		}
	}
	return nil
}

// ListenDeltas turns the totals a backend reports into what was added since
// the previous call.
type ListenDeltas struct {
	prev map[int]core.SubBandListen
}

// Since returns the sub-bands whose totals grew, with only the growth. A
// total that went back means the backend restarted and counts whole.
func (d *ListenDeltas) Since(totals []core.SubBandListen) []core.SubBandListen {
	if d.prev == nil {
		d.prev = make(map[int]core.SubBandListen)
	}
	var out []core.SubBandListen
	for _, t := range totals {
		p := d.prev[t.SubBand]
		if t.Listened < p.Listened || t.Visits < p.Visits || t.Packets < p.Packets {
			p = core.SubBandListen{}
		}
		delta := core.SubBandListen{
			SubBand:  t.SubBand,
			Listened: t.Listened - p.Listened,
			Visits:   t.Visits - p.Visits,
			Packets:  t.Packets - p.Packets,
		}
		d.prev[t.SubBand] = t
		if delta.Listened > 0 || delta.Visits > 0 || delta.Packets > 0 {
			out = append(out, delta)
		}
	}
	return out
}

// ListenSink stores listening time. *store.Store implements it.
type ListenSink interface {
	AddSubBandListen(ctx context.Context, at time.Time, l []core.SubBandListen) error
}

// RecordListenTime stores, every interval, what the radio listened to since
// the last save, and once more when ctx ends. It returns when ctx ends.
func RecordListenTime(ctx context.Context, m *Manager, sink ListenSink, interval time.Duration) {
	var deltas ListenDeltas
	save := func(saveCtx context.Context) {
		added := deltas.Since(m.ListenTotals())
		if len(added) == 0 {
			return
		}
		if err := sink.AddSubBandListen(saveCtx, time.Now().UTC(), added); err != nil {
			log.Printf("[coverage] storing listening time failed: %v", err)
		}
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			// ctx is already cancelled, so the last save gets its own.
			last, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			save(last)
			cancel()
			return
		case <-ticker.C:
			save(ctx)
		}
	}
}
