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
	ctx  context.Context
	repo *repository.Repository
}

func New(ctx context.Context, repo *repository.Repository) *Service {
	return &Service{ctx: ctx, repo: repo}
}

// GetInstrument checks for an underlying before looking up an option contract.
func (s *Service) GetInstrument(symbol string) (*models.Instrument, error) {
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
	var candles []models.Candle
	var err error
	// The option range includes its end, while the underlying range excludes it.
	switch {
	case instrument == nil:
		return nil, errors.New("missing instrument")
	case instrument.IsOption():
		candles, err = s.repo.GetOptionCandles(s.ctx, instrument.Contract.ID, at, at, models.Timeframe1m)
	case instrument.Underlying != nil:
		candles, err = s.repo.GetUnderlyingCandles(s.ctx, instrument.Underlying.ID, at, at.Add(time.Minute), models.Timeframe1m)
	default:
		return nil, fmt.Errorf("missing metadata for %q", instrument.TradingSymbol)
	}
	if err != nil {
		return nil, fmt.Errorf("current candle for %q: %w", instrument.TradingSymbol, err)
	}
	if len(candles) == 0 || !candles[0].Timestamp.Equal(at) {
		return nil, nil
	}
	return &candles[0], nil
}
