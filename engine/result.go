package engine

// BacktestResult retains execution ledgers for the script-requested simulations.
type BacktestResult struct {
	Executions []*Execution
}
