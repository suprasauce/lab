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

// Only advance the sweep date. Historical requests can arrive out of order.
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
		w.byTime[rows[i].Timestamp.UTC()] = &rows[i]
	}
	return w
}

func (w *candleWindow) between(start, end time.Time) []models.Candle {
	if start.Equal(end) {
		if candle := w.byTime[start.UTC()]; candle != nil {
			// Position accounting can mutate its snapshot independently.
			return []models.Candle{*candle}
		}
		return []models.Candle{}
	}
	first := sort.Search(len(w.rows), func(i int) bool { return !w.rows[i].Timestamp.Before(start) })
	last := sort.Search(len(w.rows), func(i int) bool { return w.rows[i].Timestamp.After(end) })
	return w.rows[first:last:last]
}
