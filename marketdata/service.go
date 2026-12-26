// Package marketdata provides instrument and candle lookups for one simulation.
package marketdata

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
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

// GetCandles includes the current IST date and the preceding days-1 dates.
// The current tick is inclusive, even when its window contains later rows.
func (s *Service) GetCandles(symbol string, at time.Time, days int) (CandleRange, error) {
	if days < 1 || days > candleWindowDays {
		return CandleRange{}, fmt.Errorf("days must be between 1 and %d", candleWindowDays)
	}
	instrument, err := s.GetInstrument(symbol)
	if err != nil {
		return CandleRange{}, fmt.Errorf("resolve instrument %q: %w", symbol, err)
	}
	at = at.Truncate(time.Minute)
	pair, err := s.windowsFor(instrument, at)
	if err != nil {
		return CandleRange{}, err
	}
	start := marketDay(at).AddDate(0, 0, 1-days)
	result := CandleRange{current: pair.current.between(start, at)}
	if start.Before(pair.current.start) {
		if pair.previous == nil {
			pair.previous, err = s.loadWindow(instrument, pair.current.start.AddDate(0, 0, -candleWindowDays))
			if err != nil {
				return CandleRange{}, err
			}
		}
		result.previous = pair.previous.between(start, at)
	}
	return result, nil
}

// GetInstrumentCandle gives position accounting an independent exact-minute snapshot.
func (s *Service) GetInstrumentCandle(instrument *models.Instrument, at time.Time) (*models.Candle, error) {
	at = at.Truncate(time.Minute)
	pair, err := s.windowsFor(instrument, at)
	if err != nil {
		return nil, err
	}
	candle := pair.current.byTime[at.UTC()]
	if candle == nil {
		return nil, nil
	}
	snapshot := *candle
	return &snapshot, nil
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
		start := marketDay(at)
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
	var rows []models.Candle
	var err error
	if instrument.IsOption() {
		rows, err = s.repo.GetOptionCandles(s.ctx, instrument.Contract.ID, start, end, models.Timeframe1m)
	} else {
		rows, err = s.repo.GetUnderlyingCandles(s.ctx, instrument.Underlying.ID, start, end, models.Timeframe1m)
	}
	if err != nil {
		return nil, fmt.Errorf("load candles for %q: %w", instrument.TradingSymbol, err)
	}
	return newCandleWindow(start, end, rows), nil
}
