package engine

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"optionsbacktest/chart"
	"optionsbacktest/models"
	"optionsbacktest/options"
	"optionsbacktest/repository"
)

// Execution contains positions and their trades and P&L histories for one simulation.
type Execution struct {
	ID            string
	Time          time.Time
	tradeSequence int
	instruments   map[string]*instrument
	// candles indexes each requested instrument's current-day candles by timestamp.
	// An empty inner map means the day was fetched but had no candles.
	candles   map[string]map[time.Time]*models.Candle
	Positions []*models.Position
	Chart     *chart.ChartService     `json:"-"`
	Options   *options.OptionsService `json:"-"`
	ctx       context.Context
	repo      *repository.Repository
}

func newExecution(ctx context.Context, repo *repository.Repository, simulationID string) *Execution {
	e := &Execution{ID: simulationID, ctx: ctx, repo: repo}
	e.Chart = chart.NewChartService(ctx, repo, e)
	e.Options = options.NewOptionsService(ctx, repo, e)
	return e
}

// Now returns the time of the current simulation tick.
func (e *Execution) Now() time.Time { return e.Time }

// PlaceTrade executes immediately at the script-supplied price in paise.
func (e *Execution) PlaceTrade(tradingSymbol string, quantity int64, price models.Price) (string, error) {
	trade := models.Trade{SimulationID: e.ID, TradingSymbol: tradingSymbol, Quantity: quantity, Price: price, Timestamp: e.Time}
	if err := trade.Validate(); err != nil {
		return "", err
	}
	instrument, err := e.resolveInstrument(tradingSymbol)
	if err != nil {
		return "", fmt.Errorf("resolve instrument %q: %w", tradingSymbol, err)
	}
	var position *models.Position
	for _, candidate := range e.Positions {
		if candidate.TradingSymbol == tradingSymbol {
			position = candidate
			break
		}
	}
	if position != nil && position.Quantity != 0 {
		previousQuantity := position.Quantity
		previousSize, tradeSize := previousQuantity, quantity
		if previousSize < 0 {
			previousSize = -previousSize
		}
		if tradeSize < 0 {
			tradeSize = -tradeSize
		}
		closing := position.Quantity < 0 && quantity > 0 || position.Quantity > 0 && quantity < 0
		if !closing {
			// Round the weighted average to the nearest paise. Added exposure is
			// not marked using the unfinished candle's Close.
			totalSize := previousSize + tradeSize
			position.AveragePrice = (position.AveragePrice*models.Price(previousSize) + price*models.Price(tradeSize) + models.Price(totalSize/2)) / models.Price(totalSize)
			position.Quantity += quantity
		} else {
			closedQuantity := previousQuantity
			if tradeSize < previousSize {
				closedQuantity = -quantity
			}
			position.RealizedPnL += (price - position.AveragePrice) * models.Price(closedQuantity) * instrument.multiplier()
			position.Quantity += quantity
			if tradeSize < previousSize {
				// Retain only the completed-candle mark of the remaining exposure.
				position.UnrealizedPnL = position.UnrealizedPnL * models.Price(position.Quantity) / models.Price(previousQuantity)
			} else {
				position.UnrealizedPnL = 0
				if position.Quantity == 0 {
					position.Candle = nil
				} else {
					// The same position holds the excess in the opposite direction.
					position.AveragePrice = price
				}
			}
		}
	} else {
		candle, err := e.currentCandle(instrument)
		if err != nil {
			return "", err
		}
		if position == nil {
			position = &models.Position{SimulationID: e.ID, TradingSymbol: tradingSymbol}
			e.Positions = append(e.Positions, position)
		}
		position.Quantity, position.AveragePrice, position.Candle = quantity, price, candle
		position.UnrealizedPnL = 0
	}
	e.tradeSequence++
	trade.ID = fmt.Sprintf("%s/%d", e.ID, e.tradeSequence)
	position.Trades = append(position.Trades, trade)
	return trade.ID, nil
}

// GetPositions returns the matching position, if any, whether open or closed.
func (e *Execution) GetPositions(tradingSymbol string) []*models.Position {
	positions := make([]*models.Position, 0)
	for _, position := range e.Positions {
		if position.TradingSymbol == tradingSymbol {
			positions = append(positions, position)
		}
	}
	return positions
}

// advance marks the candle that just finished, then exposes current-minute OHLC.
func (e *Execution) advance(at time.Time) error {
	if !calendarDate(e.Time).Equal(calendarDate(at)) {
		clear(e.candles)
	}
	e.Time = at
	for _, position := range e.Positions {
		completed := position.Candle
		position.Candle = nil
		if position.Quantity == 0 {
			position.UnrealizedPnL = 0

		} else {
			candle, err := e.GetCandle(position.TradingSymbol)
			if err != nil {
				return err
			}
			position.Candle = candle
			if completed != nil && completed.Timestamp.Add(candleInterval).Equal(at) {
				instrument, err := e.resolveInstrument(position.TradingSymbol)
				if err != nil {
					return err
				}
				position.UnrealizedPnL = (completed.Close - position.AveragePrice) * models.Price(position.Quantity) * instrument.multiplier()
			}
		}
		position.PnLHistory = appendPnLChange(position.PnLHistory, at, position.RealizedPnL, position.UnrealizedPnL)
	}
	return nil
}

// GetCandle exposes full OHLC for the current simulation minute, or nil if missing.
// Scripts are responsible for the chronological use of these values.
func (e *Execution) GetCandle(symbol string) (*models.Candle, error) {
	instrument, err := e.resolveInstrument(symbol)
	if err != nil {
		return nil, fmt.Errorf("resolve instrument %q: %w", symbol, err)
	}
	return e.currentCandle(instrument)
}

func (e *Execution) currentCandle(instrument *instrument) (*models.Candle, error) {
	dayCandles, ok := e.candles[instrument.TradingSymbol]
	if !ok {
		day := calendarDate(e.Time)
		candles, err := e.instrumentCandles(instrument, day, day.AddDate(0, 0, 1))
		if err != nil {
			return nil, fmt.Errorf("current candle for %q: %w", instrument.TradingSymbol, err)
		}
		dayCandles = make(map[time.Time]*models.Candle, len(candles))
		for i := range candles {
			dayCandles[candles[i].Timestamp.In(marketLocation)] = &candles[i]
		}
		if e.candles == nil {
			e.candles = make(map[string]map[time.Time]*models.Candle)
		}
		e.candles[instrument.TradingSymbol] = dayCandles
	}
	return dayCandles[e.Time.Truncate(time.Minute).In(marketLocation)], nil
}

// Resolve and reuse instrument metadata independently of trade history.
func (e *Execution) resolveInstrument(tradingSymbol string) (*instrument, error) {
	if cached := e.instruments[tradingSymbol]; cached != nil {
		return cached, nil
	}
	asset := &instrument{TradingSymbol: tradingSymbol}
	underlying, err := e.repo.GetUnderlying(e.ctx, tradingSymbol)
	if err == nil {
		asset.Underlying = &underlying
	} else {
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		contract, err := e.repo.GetOptionContractByTradingSymbol(e.ctx, tradingSymbol)
		if err != nil {
			return nil, err
		}
		asset.Contract = &contract
	}
	if e.instruments == nil {
		e.instruments = make(map[string]*instrument)
	}
	e.instruments[tradingSymbol] = asset
	return asset, nil
}

// instrumentCandles uses an exclusive end for both instrument kinds.
func (e *Execution) instrumentCandles(instrument *instrument, start, end time.Time) ([]models.Candle, error) {
	if instrument.Underlying != nil {
		return e.repo.GetUnderlyingCandles(e.ctx, instrument.Underlying.ID, start, end, models.Timeframe1m)
	}
	return e.repo.GetOptionCandles(e.ctx, instrument.Contract.ID, start, end.Add(-time.Microsecond), models.Timeframe1m)
}

// Empty history represents zero. All changes in one callback are sampled together.
func appendPnLChange(history []models.PnLPoint, at time.Time, realized, unrealized models.Price) []models.PnLPoint {
	previous := models.PnLPoint{}
	if len(history) > 0 {
		previous = history[len(history)-1]
	}
	if realized != previous.RealizedPnL || unrealized != previous.UnrealizedPnL {
		history = append(history, models.PnLPoint{Timestamp: at, RealizedPnL: realized, UnrealizedPnL: unrealized})
	}
	return history
}
