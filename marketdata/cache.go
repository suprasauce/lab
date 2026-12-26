package marketdata

import (
	"fmt"
	"sort"
	"time"

	"optionsbacktest/models"
)

const candleWindowDays = 30

var marketLocation = func() *time.Location {
	location, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		panic(fmt.Errorf("load market timezone: %w", err))
	}
	return location
}()

// One simulation owns the cache and accesses it sequentially.
type cache struct {
	instruments map[string]*models.Instrument
	windows     map[candleKey]*windowPair
	nextSweep   time.Time
}

// Underlyings and contracts have independent database IDs.
type candleKey struct {
	id       int64
	isOption bool
}

type windowPair struct {
	previous, current *candleWindow
}

type candleWindow struct {
	rows       []models.Candle
	start, end time.Time // [start, end) in market time, including gaps and empty days
	byTime     map[time.Time]*models.Candle
}

func newCache() cache {
	return cache{
		instruments: make(map[string]*models.Instrument),
		windows:     make(map[candleKey]*windowPair),
	}
}

func marketDay(at time.Time) time.Time {
	y, m, d := at.In(marketLocation).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, marketLocation)
}

// Sweep by simulation time, never by the date of a historical lookup.
func (c *cache) windowsFor(key candleKey, at time.Time) *windowPair {
	if !at.Before(c.nextSweep) {
		today := marketDay(at)
		oldest := today.AddDate(0, 0, 1-candleWindowDays)
		for k, pair := range c.windows {
			if pair.current != nil && !today.Before(pair.current.end) {
				pair.previous, pair.current = pair.current, nil
			}
			if pair.previous != nil && !pair.previous.end.After(oldest) {
				pair.previous = nil
			}
			if pair.current == nil && pair.previous == nil {
				delete(c.windows, k)
			}
		}
		c.nextSweep = today.AddDate(0, 0, 1)
	}
	if c.windows[key] == nil {
		c.windows[key] = &windowPair{}
	}
	return c.windows[key]
}

// Repository queries return rows in ascending time order. Cache gaps too.
func newCandleWindow(start, end time.Time, rows []models.Candle) *candleWindow {
	w := &candleWindow{start: start, end: end, rows: rows, byTime: make(map[time.Time]*models.Candle, len(rows))}
	for i := range rows {
		rows[i].Timestamp = rows[i].Timestamp.In(marketLocation)
		w.byTime[rows[i].Timestamp.UTC()] = &rows[i]
	}
	return w
}

func (w *candleWindow) between(start, end time.Time) []models.Candle {
	first := sort.Search(len(w.rows), func(i int) bool { return !w.rows[i].Timestamp.Before(start) })
	last := sort.Search(len(w.rows), func(i int) bool { return w.rows[i].Timestamp.After(end) })
	return w.rows[first:last:last]
}

// CandleRange is a chronological read-only view of at most two cached windows.
type CandleRange struct {
	previous, current []models.Candle
}

func (r CandleRange) Len() int { return len(r.previous) + len(r.current) }

// At returns a shared candle. Callers must not modify it.
func (r CandleRange) At(i int) *models.Candle {
	if i < len(r.previous) {
		return &r.previous[i]
	}
	return &r.current[i-len(r.previous)]
}
