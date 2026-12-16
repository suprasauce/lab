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

// GetCandle resolves a trading symbol and returns its full OHLC for the requested minute.
func (s *Service) GetCandle(symbol string, at time.Time) (*models.Candle, error) {
	instrument, err := s.GetInstrument(symbol)
	if err != nil {
		return nil, fmt.Errorf("resolve instrument %q: %w", symbol, err)
	}
	return s.GetInstrumentCandle(instrument, at)
}

// GetInstrumentCandle reads the requested minute for a resolved instrument, or nil for a gap.
func (s *Service) GetInstrumentCandle(instrument *models.Instrument, at time.Time) (*models.Candle, error) {
	at = at.Truncate(time.Minute)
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
	if window := s.cache.window(key, at); window != nil {
		return window.candle(at), nil
	}
	start := marketDay(at)
	end := start.AddDate(0, 0, candleWindowDays)
	var rows []models.Candle
	var err error
	if key.isOption {
		// Option queries include the end timestamp. Keep the next window exclusive.
		rows, err = s.repo.GetOptionCandles(s.ctx, key.id, start, end.Add(-time.Microsecond), models.Timeframe1m)
	} else {
		rows, err = s.repo.GetUnderlyingCandles(s.ctx, key.id, start, end, models.Timeframe1m)
	}
	if err != nil {
		return nil, fmt.Errorf("current candle for %q: %w", instrument.TradingSymbol, err)
	}
	window := s.cache.storeWindow(key, start, end, rows)
	return window.candle(at), nil
}
