package engine

import "optionsbacktest/models"

// BacktestResult keeps simulation results in the order requested by the script.
type BacktestResult struct {
	Simulations []*SimulationResult
}

// SimulationResult retains the position ledger even if a simulation stopped early.
type SimulationResult struct {
	ID        string
	Positions []*models.Position
}
