package gateway

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/electroniccats/chirpcat/internal/core"
)

// listeningBackend reports listening totals like the radio backend.
type listeningBackend struct {
	mockBackend
	mu     sync.Mutex
	totals []core.SubBandListen
}

func (b *listeningBackend) ListenTotals() []core.SubBandListen {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]core.SubBandListen(nil), b.totals...)
}

func (b *listeningBackend) set(totals []core.SubBandListen) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.totals = totals
}

func TestManager_ListenTotalsComeFromTheRunningBackendThatReportsThem(t *testing.T) {
	m := NewManager()
	radio := &listeningBackend{mockBackend: mockBackend{name: "radio"}}
	radio.set([]core.SubBandListen{{SubBand: 8, Listened: 3 * time.Second, Visits: 1, Packets: 2}})
	m.Register(&mockBackend{name: "plain"})
	m.Register(radio)
	if err := m.StartAll(context.Background(), make(chan *core.PacketEvent, 1)); err != nil {
		t.Fatal(err)
	}

	got := m.ListenTotals()
	if len(got) != 1 || got[0].SubBand != 8 || got[0].Listened != 3*time.Second || got[0].Packets != 2 {
		t.Errorf("ListenTotals() = %+v, want the radio's totals", got)
	}
}

func TestListenDeltas_ReturnOnlyWhatWasAddedSinceTheLastCall(t *testing.T) {
	var d ListenDeltas

	first := d.Since([]core.SubBandListen{{SubBand: 1, Listened: 3 * time.Second, Visits: 1, Packets: 0}})
	if len(first) != 1 || first[0].Listened != 3*time.Second || first[0].Visits != 1 {
		t.Fatalf("first = %+v, want the whole total", first)
	}

	second := d.Since([]core.SubBandListen{
		{SubBand: 1, Listened: 9 * time.Second, Visits: 3, Packets: 4},
		{SubBand: 2, Listened: 0, Visits: 0, Packets: 0},
	})
	if len(second) != 1 {
		t.Fatalf("second = %+v, want one entry (nothing was added on SB2)", second)
	}
	if second[0].SubBand != 1 || second[0].Listened != 6*time.Second || second[0].Visits != 2 || second[0].Packets != 4 {
		t.Errorf("second = %+v, want SB1 +6s +2 visits +4 packets", second[0])
	}
}

func TestListenDeltas_ATotalThatWentBackMeansTheBackendRestarted(t *testing.T) {
	var d ListenDeltas
	d.Since([]core.SubBandListen{{SubBand: 1, Listened: time.Hour, Visits: 900, Packets: 50}})

	got := d.Since([]core.SubBandListen{{SubBand: 1, Listened: 3 * time.Second, Visits: 1, Packets: 1}})
	if len(got) != 1 || got[0].Listened != 3*time.Second || got[0].Visits != 1 || got[0].Packets != 1 {
		t.Errorf("after restart = %+v, want the new total counted whole", got)
	}
}

// listenSink remembers what RecordListenTime stored.
type listenSink struct {
	mu    sync.Mutex
	saved []core.SubBandListen
}

func (s *listenSink) AddSubBandListen(ctx context.Context, at time.Time, l []core.SubBandListen) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saved = append(s.saved, l...)
	return nil
}

func (s *listenSink) total() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	var sum time.Duration
	for _, l := range s.saved {
		sum += l.Listened
	}
	return sum
}

func TestRecordListenTime_StoresWhatIsLeftWhenItStops(t *testing.T) {
	m := NewManager()
	radio := &listeningBackend{mockBackend: mockBackend{name: "radio"}}
	m.Register(radio)
	if err := m.StartAll(context.Background(), make(chan *core.PacketEvent, 1)); err != nil {
		t.Fatal(err)
	}
	sink := &listenSink{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		// An interval this long never fires in the test: only the final
		// save at shutdown can store anything.
		RecordListenTime(ctx, m, sink, time.Hour)
		close(done)
	}()

	radio.set([]core.SubBandListen{{SubBand: 3, Listened: 42 * time.Second, Visits: 14, Packets: 1}})
	cancel()
	<-done

	if got := sink.total(); got != 42*time.Second {
		t.Errorf("stored %v, want 42s", got)
	}
}
