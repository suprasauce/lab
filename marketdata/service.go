// Package marketdata provides instrument and candle lookups for one simulation.
package marketdata

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"optionsbacktest/models"
	"optionsbacktest/repository"
)

type Service struct {
	ctx   context.Context
	repo  *repository.Repository
	cache cache
}

func New(ctx context.Context, repo *repository.Repository) *Service {
	return &Service{ctx: ctx, repo: repo, cache: newCache()}
}

// GetInstrument returns shared, read-only metadata for this execution.
func (s *Service) GetInstrument(symbol string) (*models.Instrument, error) {
	if asset := s.cache.instruments[symbol]; asset != nil {
		return asset, nil
	}
	asset, err := s.resolveInstrument(symbol)
	if err != nil {
		return nil, err
	}
	s.cache.instruments[symbol] = asset
	return asset, nil
}

func (s *Service) resolveInstrument(symbol string) (*models.Instrument, error) {
	underlying, err := s.repo.GetUnderlying(s.ctx, symbol)
	if err == nil {
		return &models.Instrument{TradingSymbol: symbol, Underlying: &underlying}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	contract, err := s.repo.GetOptionContractByTradingSymbol(s.ctx, symbol)
	if err != nil {
		return nil, err
	}
	return &models.Instrument{TradingSymbol: symbol, Contract: &contract}, nil
}

// GetCandles returns a read-only chronological slice. Both bounds are inclusive
// candle opening times. Equal bounds request only that minute, never a nearby bar.
func (s *Service) GetCandles(symbol string, from, to time.Time, interval models.Interval) ([]models.Candle, error) {
	if strings.TrimSpace(symbol) == "" {
		return nil, errors.New("symbol must be nonempty")
	}
	if interval != models.Interval1m {
		return nil, fmt.Errorf("unsupported interval %q: expected 1m", interval)
	}
	if from.After(to) {
		return nil, errors.New("from_time must not be after to_time")
	}
	if !from.Equal(from.Truncate(time.Minute)) || !to.Equal(to.Truncate(time.Minute)) {
		return nil, errors.New("candle bounds must be whole minutes")
	}
	instrument, err := s.GetInstrument(symbol)
	if err != nil {
		return nil, fmt.Errorf("resolve instrument %q: %w", symbol, err)
	}
	pair, err := s.windowsFor(instrument, to)
	if err != nil {
		return nil, err
	}
	if !from.Before(pair.current.start) {
		return pair.current.between(from, to), nil
	}

	previousStart := pair.current.start.AddDate(0, 0, -candleWindowDays)
	if from.Before(previousStart) {
		// Non-script callers may request data outside both cached windows.
		return s.readRows(instrument, from, to.Add(time.Minute))
	}
	if pair.previous == nil {
		pair.previous, err = s.loadWindow(instrument, previousStart)
		if err != nil {
			return nil, err
		}
	}
	previous := pair.previous.between(from, to)
	if to.Before(pair.current.start) {
		return previous, nil
	}
	return slices.Concat(previous, pair.current.between(from, to)), nil
}

func (s *Service) windowsFor(instrument *models.Instrument, at time.Time) (*windowPair, error) {
	var key candleKey
	switch {
	case instrument == nil:
		return nil, errors.New("missing instrument")
	case instrument.IsOption():
		key = candleKey{id: instrument.Contract.ID, isOption: true}
	case instrument.Underlying != nil:
		key = candleKey{id: instrument.Underlying.ID}
	default:
		return nil, fmt.Errorf("missing metadata for %q", instrument.TradingSymbol)
	}
	pair := s.cache.windowsFor(key, at)
	if pair.current == nil {
		// Anchor new windows to the latest date seen by this simulation,
		// even when the first request for this symbol is historical.
		start := s.cache.nextSweep.AddDate(0, 0, -1)
		if pair.previous != nil {
			start = pair.previous.end
		}
		window, err := s.loadWindow(instrument, start)
		if err != nil {
			return nil, err
		}
		pair.current = window
	}
	return pair, nil
}

func (s *Service) loadWindow(instrument *models.Instrument, start time.Time) (*candleWindow, error) {
	end := start.AddDate(0, 0, candleWindowDays)
	rows, err := s.readRows(instrument, start, end)
	if err != nil {
		return nil, err
	}
	return newCandleWindow(start, end, rows), nil
}

// Repository ranges use an exclusive upper bound.
func (s *Service) readRows(instrument *models.Instrument, start, end time.Time) ([]models.Candle, error) {
	var rows []models.Candle
	var err error
	if instrument.IsOption() {
		rows, err = s.repo.GetOptionCandles(s.ctx, instrument.Contract.ID, start, end, models.Interval1m)
	} else {
		rows, err = s.repo.GetUnderlyingCandles(s.ctx, instrument.Underlying.ID, start, end, models.Interval1m)
	}
	if err != nil {
		return nil, fmt.Errorf("load candles for %q: %w", instrument.TradingSymbol, err)
	}
	for i := range rows {
		rows[i].Timestamp = rows[i].Timestamp.In(marketLocation)
	}
	return rows, nil
}
