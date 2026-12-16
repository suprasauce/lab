package scripting

import (
	"fmt"

	"go.starlark.net/starlark"
	"go.starlark.net/starlarkstruct"
)

func getPositions(thread *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	c, ok := getStrategyContext(thread)
	if !ok || c.running || c.execution == nil {
		return nil, fmt.Errorf("%s is only available during on_candle", b.Name())
	}
	var tradingSymbol string
	if err := starlark.UnpackArgs(b.Name(), args, kwargs, "tradingsymbol", &tradingSymbol); err != nil {
		return nil, err
	}
	positions := c.execution.GetPositions(tradingSymbol)
	values := make([]starlark.Value, 0, len(positions))
	for _, position := range positions {
		status := "CLOSED"
		if position.Quantity != 0 {
			status = "OPEN"
		}
		value := starlarkstruct.FromStringDict(starlark.String("position"), starlark.StringDict{
			"status":        starlark.String(status),
			"simulation_id": starlark.String(position.SimulationID),
			"realized_pnl":  starlark.Float(float64(position.RealizedPnL) / 100),
			"quantity":      starlark.MakeInt64(position.Quantity),
			"average_price": starlark.Float(float64(position.AveragePrice) / 100),
		})
		value.Freeze()
		values = append(values, value)
	}
	return starlark.NewList(values), nil
}
