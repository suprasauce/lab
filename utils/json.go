package utils

import (
	"encoding/json"
	"fmt"
	"math/big"
	"time"

	"optionsbacktest/engine"
	"optionsbacktest/models"
)

type backtestTrade struct {
	ID        string      `json:"id"`
	Timestamp string      `json:"timestamp"`
	Price     json.Number `json:"price"`
	Quantity  int64       `json:"quantity"`
}

type backtestPosition struct {
	TradingSymbol string          `json:"tradingsymbol"`
	Quantity      int64           `json:"quantity"`
	AveragePrice  json.Number     `json:"average_price"`
	RealizedPnL   json.Number     `json:"realized_pnl"`
	UnrealizedPnL json.Number     `json:"unrealized_pnl"`
	PnLHistory    [][3]any        `json:"pnl_history"`
	Trades        []backtestTrade `json:"trades"`
}

type backtestSimulation struct {
	ID        string             `json:"id"`
	Positions []backtestPosition `json:"positions"`
}

// MarshalBacktestResult serializes each simulation's positions, P&L history and trades.
// Prices and realized P&L are in rupees with exact paise precision.
func MarshalBacktestResult(result *engine.BacktestResult) ([]byte, error) {
	if result == nil {
		return nil, fmt.Errorf("backtest result cannot be nil")
	}
	location, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		return nil, fmt.Errorf("load result timezone: %w", err)
	}
	output := struct {
		Simulations []backtestSimulation `json:"simulations"`
	}{Simulations: make([]backtestSimulation, 0, len(result.Simulations))}
	for _, simulation := range result.Simulations {
		if simulation == nil {
			return nil, fmt.Errorf("backtest simulation is nil")
		}
		entry := backtestSimulation{ID: simulation.ID, Positions: make([]backtestPosition, 0, len(simulation.Positions))}
		for _, position := range simulation.Positions {
			if position == nil {
				return nil, fmt.Errorf("backtest position is nil")
			}
			if position.Instrument == nil {
				return nil, fmt.Errorf("backtest position instrument is nil")
			}
			trades := make([]backtestTrade, 0, len(position.Trades))
			for _, trade := range position.Trades {
				trades = append(trades, backtestTrade{
					ID:        trade.ID,
					Timestamp: trade.Timestamp.In(location).Format(time.RFC3339),
					Price:     json.Number(formatPrice(trade.Price)), Quantity: trade.Quantity,
				})
			}
			entry.Positions = append(entry.Positions, backtestPosition{
				TradingSymbol: position.Instrument.TradingSymbol,
				Quantity:      position.Quantity, AveragePrice: json.Number(formatPrice(position.AveragePrice)),
				RealizedPnL:   json.Number(formatPrice(position.RealizedPnL)),
				UnrealizedPnL: json.Number(formatPrice(position.UnrealizedPnL)),
				PnLHistory:    marshalPnLHistory(position.PnLHistory, location),
				Trades:        trades,
			})
		}
		output.Simulations = append(output.Simulations, entry)
	}
	return json.Marshal(output)
}

func formatPrice(price models.Price) string { return big.NewRat(int64(price), 100).FloatString(2) }

func marshalPnLHistory(history []models.PnLPoint, location *time.Location) [][3]any {
	output := make([][3]any, 0, len(history))
	for _, point := range history {
		output = append(output, [3]any{point.Timestamp.In(location).Format(time.RFC3339), json.Number(formatPrice(point.RealizedPnL)), json.Number(formatPrice(point.UnrealizedPnL))})
	}
	return output
}
