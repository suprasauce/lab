package scripting

import (
	"fmt"
	"time"

	"go.starlark.net/starlark"
)

func simulate(thread *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	c, ok := getStrategyContext(thread)
	if !ok || !c.running {
		return nil, fmt.Errorf("simulate is only available during run outside a simulation")
	}
	var start, end string
	var onCandle starlark.Callable
	if err := starlark.UnpackArgs(b.Name(), args, kwargs, "start_date", &start, "end_date", &end, "on_candle", &onCandle); err != nil {
		return nil, err
	}
	startDate, err := time.Parse(time.DateOnly, start)
	if err != nil {
		return nil, fmt.Errorf("start_date: %w", err)
	}
	endDate, err := time.Parse(time.DateOnly, end)
	if err != nil {
		return nil, fmt.Errorf("end_date: %w", err)
	}
	if startDate.After(endDate) {
		return nil, fmt.Errorf("start_date must not be after end_date")
	}
	if err := c.simulateRange(startDate, endDate, onCandle); err != nil {
		return nil, err
	}
	return starlark.None, nil
}
