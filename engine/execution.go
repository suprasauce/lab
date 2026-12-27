package engine

import (
	"context"
	"fmt"
	"time"

	"optionsbacktest/marketdata"
	"optionsbacktest/models"
	"optionsbacktest/options"
	"optionsbacktest/repository"
)

// Execution contains positions and their trades and P&L histories for one simulation.
type Execution struct {
	ID            string
	Time          time.Time
	tradeSequence int
	MarketData    *marketdata.Service `json:"-"`
	Positions     []*models.Position
	Options       *options.OptionsService `json:"-"`
}

func newExecution(ctx context.Context, repo *repository.Repository, simulationID string) *Execution {
	e := &Execution{ID: simulationID}
	e.MarketData = marketdata.New(ctx, repo)
	e.Options = options.NewOptionsService(ctx, repo, e, e.MarketData)
	return e
}

// Now returns the time of the current simulation tick.
func (e *Execution) Now() time.Time { return e.Time }

// GetCandles permits the current IST date and the preceding 29 calendar dates.
func (e *Execution) GetCandles(symbol string, from, to time.Time, interval models.Interval) ([]models.Candle, error) {
	if to.After(e.Time) {
		return nil, fmt.Errorf("to_time cannot be after the current tick")
	}
	if from.Before(calendarDate(e.Time.In(marketLocation)).AddDate(0, 0, -29)) {
		return nil, fmt.Errorf("from_time exceeds the 30-calendar-day lookback")
	}
	return e.MarketData.GetCandles(symbol, from, to, interval)
}

// finish drops runtime candle references and hands the position ledger to the result.
func (e *Execution) finish() *SimulationResult {
	for _, position := range e.Positions {
		position.CurrentCandle = nil
	}
	return &SimulationResult{ID: e.ID, Positions: e.Positions}
}

// PlaceTrade executes signed units at the supplied price in paise.
func (e *Execution) PlaceTrade(tradingSymbol string, quantity int64, price models.Price) (string, error) {
	trade := models.Trade{SimulationID: e.ID, TradingSymbol: tradingSymbol, Quantity: quantity, Price: price, Timestamp: e.Time}
	if err := trade.Validate(); err != nil {
		return "", err
	}
	var position *models.Position
	for _, candidate := range e.Positions {
		if candidate.Instrument.TradingSymbol == tradingSymbol {
			position = candidate
			break
		}
	}
	isNew := position == nil
	if isNew {
		instrument, err := e.MarketData.GetInstrument(tradingSymbol)
		if err != nil {
			return "", fmt.Errorf("resolve instrument %q: %w", tradingSymbol, err)
		}
		position = &models.Position{SimulationID: e.ID, Instrument: instrument}
	}
	lotSize := position.Instrument.LotSize()
	if lotSize <= 0 {
		return "", fmt.Errorf("invalid lot size %d for %q", lotSize, tradingSymbol)
	}
	if quantity%lotSize != 0 {
		return "", fmt.Errorf("quantity %d for %q must be a multiple of lot size %d", quantity, tradingSymbol, lotSize)
	}
	if position.Quantity != 0 {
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
			position.RealizedPnL += (price - position.AveragePrice) * models.Price(closedQuantity)
			position.Quantity += quantity
			if tradeSize < previousSize {
				// Retain only the completed-candle mark of the remaining exposure.
				position.UnrealizedPnL = position.UnrealizedPnL * models.Price(position.Quantity) / models.Price(previousQuantity)
			} else {
				position.UnrealizedPnL = 0
				if position.Quantity == 0 {
					position.CurrentCandle = nil
				} else {
					// The same position holds the excess in the opposite direction.
					position.AveragePrice = price
				}
			}
		}
	} else {
		bars, err := e.GetCandles(position.Instrument.TradingSymbol, e.Time, e.Time, models.Interval1m)
		if err != nil {
			return "", err
		}
		if isNew {
			e.Positions = append(e.Positions, position)
		}
		position.Quantity, position.AveragePrice = quantity, price
		position.CurrentCandle = nil
		if len(bars) != 0 {
			position.CurrentCandle = &bars[0]
		}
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
		if position.Instrument.TradingSymbol == tradingSymbol {
			positions = append(positions, position)
		}
	}
	return positions
}

// advance marks P&L from the completed candle and retains the current candle for the next tick.
func (e *Execution) advance(at time.Time) error {
	e.Time = at
	for _, position := range e.Positions {
		completed := position.CurrentCandle
		position.CurrentCandle = nil
		if position.Quantity == 0 {
			position.UnrealizedPnL = 0
		} else {
			bars, err := e.GetCandles(position.Instrument.TradingSymbol, e.Time, e.Time, models.Interval1m)
			if err != nil {
				return err
			}
			if len(bars) != 0 {
				position.CurrentCandle = &bars[0]
			}
			if completed != nil && completed.Timestamp.Add(candleInterval).Equal(at) {
				position.UnrealizedPnL = (completed.Close - position.AveragePrice) * models.Price(position.Quantity)
			}
		}
		position.PnLHistory = appendPnLChange(position.PnLHistory, at, position.RealizedPnL, position.UnrealizedPnL)
	}
	return nil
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
