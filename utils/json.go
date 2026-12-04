package utils

import (
	"encoding/json"
	"fmt"
	"math/big"
	"sort"
	"time"

	"optionsbacktest/engine"
	"optionsbacktest/models"
)

type backtestTrade struct {
	ID            string      `json:"id"`
	SimulationID  string      `json:"simulation_id"`
	TradingSymbol string      `json:"tradingsymbol"`
	Timestamp     string      `json:"timestamp"`
	Price         json.Number `json:"price"`
	Quantity      int64       `json:"quantity"`
}

type backtestPosition struct {
	SimulationID  string      `json:"simulation_id"`
	TradingSymbol string      `json:"tradingsymbol"`
	Quantity      int64       `json:"quantity"`
	AveragePrice  json.Number `json:"average_price"`
	RealizedPnL   json.Number `json:"realized_pnl"`
	UnrealizedPnL json.Number `json:"unrealized_pnl"`
	// Each point is [timestamp, realized P&L, unrealized P&L].
	PnLHistory [][3]any `json:"pnl_history"`
}

// MarshalBacktestResult serializes positions and fills without pairing trades.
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
		Positions []backtestPosition `json:"positions"`
		Trades    []backtestTrade    `json:"trades"`
	}{Positions: make([]backtestPosition, 0), Trades: make([]backtestTrade, 0)}
	for _, simulation := range result.Executions {
		if simulation == nil {
			return nil, fmt.Errorf("backtest execution is nil")
		}
		// Position histories are grouped by symbol internally; order fills by timestamp for display.
		fills := make([]models.Trade, 0)
		for _, position := range simulation.Positions {
			if position == nil {
				return nil, fmt.Errorf("backtest position is nil")
			}
			history := make([][3]any, 0, len(position.PnLHistory))
			for _, point := range position.PnLHistory {
				history = append(history, [3]any{
					point.Timestamp.In(location).Format(time.RFC3339),
					json.Number(formatPrice(point.RealizedPnL)),
					json.Number(formatPrice(point.UnrealizedPnL)),
				})
			}
			output.Positions = append(output.Positions, backtestPosition{
				SimulationID: position.SimulationID, TradingSymbol: position.TradingSymbol,
				Quantity: position.Quantity, AveragePrice: json.Number(formatPrice(position.AveragePrice)),
				RealizedPnL:   json.Number(formatPrice(position.RealizedPnL)),
				UnrealizedPnL: json.Number(formatPrice(position.UnrealizedPnL)),
				PnLHistory:    history,
			})
			fills = append(fills, position.Trades...)
		}
		sort.SliceStable(fills, func(i, j int) bool { return fills[i].Timestamp.Before(fills[j].Timestamp) })
		for _, fill := range fills {
			output.Trades = append(output.Trades, backtestTrade{
				ID: fill.ID, SimulationID: fill.SimulationID, TradingSymbol: fill.TradingSymbol,
				Timestamp: fill.Timestamp.In(location).Format(time.RFC3339),
				Price:     json.Number(formatPrice(fill.Price)), Quantity: fill.Quantity,
			})
		}
	}
	return json.Marshal(output)
}

func formatPrice(price models.Price) string { return big.NewRat(int64(price), 100).FloatString(2) }
