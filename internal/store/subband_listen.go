package store

import (
	"context"
	"fmt"
	"time"

	"github.com/electroniccats/chirpcat/internal/core"
)

// subBandListenSchema keeps one row per UTC hour and sub-band, so months of
// sweeping stay small (8 rows an hour).
const subBandListenSchema = `CREATE TABLE IF NOT EXISTS subband_listen (
	hour TEXT NOT NULL,
	sub_band INTEGER NOT NULL,
	listen_ms INTEGER NOT NULL DEFAULT 0,
	visits INTEGER NOT NULL DEFAULT 0,
	packets INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (hour, sub_band)
)`

// hourLayout is how the hour column is written. It sorts as text.
const hourLayout = "2006-01-02T15"

// AddSubBandListen adds listening time to the hour that contains at.
func (s *Store) AddSubBandListen(ctx context.Context, at time.Time, l []core.SubBandListen) error {
	hour := at.UTC().Format(hourLayout)
	for _, e := range l {
		_, err := s.db.ExecContext(ctx, `
			INSERT INTO subband_listen (hour, sub_band, listen_ms, visits, packets)
			VALUES (?, ?, ?, ?, ?)
			ON CONFLICT(hour, sub_band) DO UPDATE SET
				listen_ms = listen_ms + excluded.listen_ms,
				visits = visits + excluded.visits,
				packets = packets + excluded.packets`,
			hour, e.SubBand, e.Listened.Milliseconds(), e.Visits, e.Packets)
		if err != nil {
			return fmt.Errorf("failed to store sub-band listening time: %w", err)
		}
	}
	return nil
}

// SubBandListenHours returns the hourly rows from the hour that contains
// since (everything when since is zero), oldest first.
func (s *Store) SubBandListenHours(ctx context.Context, since time.Time) ([]core.SubBandListen, error) {
	from := ""
	if !since.IsZero() {
		from = since.UTC().Format(hourLayout)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT hour, sub_band, listen_ms, visits, packets
		FROM subband_listen WHERE hour >= ? ORDER BY hour, sub_band`, from)
	if err != nil {
		return nil, fmt.Errorf("failed to read sub-band listening time: %w", err)
	}
	defer rows.Close()

	var out []core.SubBandListen
	for rows.Next() {
		var hour string
		var ms int64
		var e core.SubBandListen
		if err := rows.Scan(&hour, &e.SubBand, &ms, &e.Visits, &e.Packets); err != nil {
			return nil, err
		}
		e.Hour, err = time.Parse(hourLayout, hour)
		if err != nil {
			return nil, fmt.Errorf("bad hour %q in subband_listen: %w", hour, err)
		}
		e.Listened = time.Duration(ms) * time.Millisecond
		out = append(out, e)
	}
	return out, rows.Err()
}

// SubBandListenTotals adds the hourly rows up per sub-band. The time
// returned is the first hour counted (zero when there are no rows).
func (s *Store) SubBandListenTotals(ctx context.Context, since time.Time) ([]core.SubBandListen, time.Time, error) {
	hours, err := s.SubBandListenHours(ctx, since)
	if err != nil || len(hours) == 0 {
		return nil, time.Time{}, err
	}
	var sum [9]core.SubBandListen
	for _, h := range hours {
		if h.SubBand < 1 || h.SubBand > 8 {
			continue
		}
		t := &sum[h.SubBand]
		t.SubBand = h.SubBand
		t.Listened += h.Listened
		t.Visits += h.Visits
		t.Packets += h.Packets
	}
	var out []core.SubBandListen
	for sb := 1; sb <= 8; sb++ {
		if sum[sb].SubBand != 0 {
			out = append(out, sum[sb])
		}
	}
	return out, hours[0].Hour, nil
}
