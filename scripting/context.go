package scripting

import (
	"context"
	"fmt"
	"time"

	"go.starlark.net/starlark"

	"optionsbacktest/engine"
)

type strategyContext struct {
	ctx           context.Context
	engine        *engine.Engine
	running       bool
	simulateRange func(time.Time, time.Time, starlark.Callable) error
	execution     *engine.Execution
	state         *starlark.Dict
}

func (*strategyContext) String() string       { return "strategy_context" }
func (*strategyContext) Type() string         { return "strategy_context" }
func (*strategyContext) Freeze()              {}
func (*strategyContext) Truth() starlark.Bool { return starlark.True }
func (*strategyContext) Hash() (uint32, error) {
	return 0, fmt.Errorf("strategy context is unhashable")
}
func (*strategyContext) AttrNames() []string {
	return []string{"get_candle", "get_lot_size", "state", "tick_time", "tick_date"}
}

func (c *strategyContext) Attr(name string) (starlark.Value, error) {
	switch name {
	case "get_candle":
		return starlark.NewBuiltin(name, c.getCandle), nil
	case "get_lot_size":
		return starlark.NewBuiltin(name, c.getLotSize), nil
	case "state":
		return c.state, nil
	case "tick_date":
		if c.execution != nil {
			return starlark.String(c.execution.Time.Format(time.DateOnly)), nil
		}
		return starlark.None, nil
	case "tick_time":
		if c.execution != nil {
			return starlark.String(c.execution.Time.Format("15:04")), nil
		}
		return starlark.None, nil

	}
	return nil, nil
}
