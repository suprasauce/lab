package marketdata

import (
	"fmt"
	"time"

	"optionsbacktest/models"
)

const candleWindowDays = 7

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
	windows     map[candleKey]*candleWindow
	nextSweep   time.Time
}

// Underlyings and contracts have independent database IDs.
type candleKey struct {
	id       int64
	isOption bool
}

type candleWindow struct {
	start, end time.Time // [start, end) in market time, including gaps and empty days
	byTime     map[time.Time]*models.Candle
}

func newCache() cache {
	return cache{
		instruments: make(map[string]*models.Instrument),
		windows:     make(map[candleKey]*candleWindow),
	}
}

func marketDay(at time.Time) time.Time {
	y, m, d := at.In(marketLocation).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, marketLocation)
}

func (c *cache) window(key candleKey, at time.Time) *candleWindow {
	// Drop expired windows even for symbols the strategy never requests again.
	if !at.Before(c.nextSweep) {
		for k, w := range c.windows {
			if !at.Before(w.end) {
				delete(c.windows, k)
			}
		}
		c.nextSweep = marketDay(at).AddDate(0, 0, 1)
	}
	w := c.windows[key]
	if w == nil || at.Before(w.start) || !at.Before(w.end) {
		return nil
	}
	return w
}

func (c *cache) storeWindow(key candleKey, start, end time.Time, rows []models.Candle) *candleWindow {
	w := &candleWindow{start: start, end: end, byTime: make(map[time.Time]*models.Candle, len(rows))}
	for i := range rows {
		w.byTime[rows[i].Timestamp.UTC()] = &rows[i]
	}
	c.windows[key] = w
	return w
}

func (w *candleWindow) candle(at time.Time) *models.Candle {
	candle := w.byTime[at.UTC()]
	if candle == nil {
		return nil
	}
	// A position can update its own candle without changing other readers' data.
	snapshot := *candle
	return &snapshot
}
