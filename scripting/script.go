// Package scripting adapts Starlark strategy callbacks to the Go engine.
package scripting

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"go.starlark.net/starlark"
	"go.starlark.net/starlarkstruct"
	"go.starlark.net/syntax"

	"optionsbacktest/engine"
)

type Script struct {
	filename string
	run      starlark.Callable
}

// LoadSource compiles a strategy directly from its stored source.
// The filename is a diagnostic label; no file is read or written.
func LoadSource(filename, source string) (*Script, error) {
	return load(filename, source)
}

func load(filename, source string) (*Script, error) {
	thread := &starlark.Thread{Name: filename}
	globals, err := starlark.ExecFileOptions(&syntax.FileOptions{}, thread, filename, source, scriptBuiltins())
	if err != nil {
		return nil, fmt.Errorf("load strategy: %w", err)
	}
	run, ok := globals["run"].(starlark.Callable)
	if !ok {
		return nil, fmt.Errorf("strategy must define run(ctx)")
	}
	globals.Freeze()
	return &Script{filename: filename, run: run}, nil
}

const strategyContextKey = "strategy_context"

func newStrategyThread(name string, c *strategyContext) *starlark.Thread {
	thread := &starlark.Thread{Name: name}
	thread.SetLocal(strategyContextKey, c)
	return thread
}

func getStrategyContext(thread *starlark.Thread) (*strategyContext, bool) {
	c, ok := thread.Local(strategyContextKey).(*strategyContext)
	return c, ok && c != nil
}

// Run calls run(ctx) once; each simulation supplies its own candle callback.
func (s *Script) Run(ctx context.Context, e *engine.Engine) (*engine.BacktestResult, error) {
	result := &engine.BacktestResult{Simulations: make([]*engine.SimulationResult, 0)}
	c := &strategyContext{ctx: ctx, engine: e, running: true, state: starlark.NewDict(0)}
	runThread := newStrategyThread(s.filename, c)
	callbackThread := newStrategyThread(s.filename+":on_candle", c)
	c.simulateRange = func(start, end time.Time, onCandle starlark.Callable) error {
		c.running = false
		defer func() { c.running = true; c.execution = nil }()
		simulation, err := e.Simulate(ctx, strconv.Itoa(len(result.Simulations)+1), start, end, func(execution *engine.Execution) error {
			c.execution = execution
			_, err := starlark.Call(callbackThread, onCandle, starlark.Tuple{c}, nil)
			if err != nil {
				return fmt.Errorf("on_candle: %w", err)
			}
			return nil
		})
		if simulation != nil {
			result.Simulations = append(result.Simulations, simulation)
		}
		return err
	}
	defer func() { c.running = false; c.execution = nil }()
	if _, err := starlark.Call(runThread, s.run, starlark.Tuple{c}, nil); err != nil {
		return result, fmt.Errorf("run: %w", err)
	}
	return result, nil
}

func scriptBuiltins() starlark.StringDict {
	return starlark.StringDict{
		"simulate":      starlark.NewBuiltin("simulate", simulate),
		"place_trade":   starlark.NewBuiltin("place_trade", placeTrade),
		"get_positions": starlark.NewBuiltin("get_positions", getPositions),
		"options": starlarkstruct.FromStringDict(starlark.String("options"), starlark.StringDict{
			"get_expiries":       starlark.NewBuiltin("options.get_expiries", getExpiries),
			"get_expiry":         starlark.NewBuiltin("options.get_expiry", getExpiry),
			"get_trading_symbol": starlark.NewBuiltin("options.get_trading_symbol", getTradingSymbol),
			"filter":             starlark.NewBuiltin("options.filter", newFilter),
		}),
		"chart": starlarkstruct.FromStringDict(starlark.String("chart"), starlark.StringDict{
			"get_candle": starlark.NewBuiltin("chart.get_candle", getCandle),
			"ema":        starlark.NewBuiltin("chart.ema", ema),
		}),
		"instrument": starlarkstruct.FromStringDict(starlark.String("instrument"), starlark.StringDict{
			"get": starlark.NewBuiltin("instrument.get", getInstrument),
		}),
		"date": starlarkstruct.FromStringDict(starlark.String("date"), starlark.StringDict{"add": starlark.NewBuiltin("date.add", addDate)}),
	}
}
