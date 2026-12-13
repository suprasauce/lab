package models

import "time"

// PnLPoint snapshots a position's cumulative P&L in paise at an advance.
type PnLPoint struct {
	Timestamp time.Time
	Value     Price
}

// Position is reused when the same symbol is reopened within a simulation.
// RealizedPnL accumulates across closes; quantity is signed lots for options or units
// for underlyings, with zero closed.
type Position struct {
	SimulationID         string
	TradingSymbol        string
	Quantity             int64
	AveragePrice         Price
	RealizedPnL          Price
	UnrealizedPnL        Price
	Trades               []Trade
	RealizedPnLHistory   []PnLPoint
	UnrealizedPnLHistory []PnLPoint
	Candle               *Candle
}
