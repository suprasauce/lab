package models

import "time"

// PnLPoint snapshots a position's cumulative P&L in paise at an advance.
type PnLPoint struct {
	Timestamp     time.Time
	RealizedPnL   Price
	UnrealizedPnL Price
}

// Position is reused when the same symbol is reopened within a simulation.
// RealizedPnL accumulates across closes; quantity is signed lots for options or units
// for underlyings, with zero closed.
type Position struct {
	SimulationID  string
	Instrument    *Instrument
	Quantity      int64
	AveragePrice  Price
	RealizedPnL   Price
	UnrealizedPnL Price
	Trades        []Trade
	PnLHistory    []PnLPoint
	// CurrentCandle holds the current minute's candle for P&L marking on the next tick.
	CurrentCandle *Candle
}
