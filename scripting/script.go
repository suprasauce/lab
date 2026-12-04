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
	thread  *starlark.Thread
	run     starlark.Callable
	context *strategyContext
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
	return &Script{thread: thread, run: run}, nil
}

// Run calls run(ctx) once; each simulation supplies its own candle callback.
func (s *Script) Run(ctx context.Context, e *engine.Engine) (*engine.BacktestResult, error) {
	result := &engine.BacktestResult{Executions: make([]*engine.Execution, 0)}
	c := &strategyContext{ctx: ctx, repo: e.Repository(), running: true, state: starlark.NewDict(0)}
	s.context = c
	callbackThread := &starlark.Thread{Name: s.thread.Name + ":on_candle"}
	callbackThread.SetLocal("strategy_context", c)
	c.getExpiries = func(underlying string, start, end time.Time, expiryType string) ([]time.Time, error) {
		return e.GetExpiries(ctx, underlying, start, end, expiryType)
	}
	c.simulateRange = func(start, end time.Time, onCandle starlark.Callable) error {
		c.running = false
		defer func() { c.running = true; c.execution = nil }()
		cycle, err := e.Simulate(ctx, strconv.Itoa(len(result.Executions)+1), start, end, func(execution *engine.Execution) error {
			c.execution = execution
			_, err := starlark.Call(callbackThread, onCandle, starlark.Tuple{c}, nil)
			if err != nil {
				return fmt.Errorf("on_candle: %w", err)
			}
			return nil
		})
		if cycle != nil {
			result.Executions = append(result.Executions, cycle.Executions...)
		}
		return err
	}
	defer func() { c.running = false; c.execution = nil }()
	if _, err := starlark.Call(s.thread, s.run, starlark.Tuple{c}, nil); err != nil {
		return result, fmt.Errorf("run: %w", err)
	}
	return result, nil
}

func scriptBuiltins() starlark.StringDict {
	return starlark.StringDict{
		"filter": starlark.NewBuiltin("filter", newFilter),
		"chart":  starlarkstruct.FromStringDict(starlark.String("chart"), starlark.StringDict{"ema": starlark.NewBuiltin("chart.ema", ema)}),
		"date":   starlarkstruct.FromStringDict(starlark.String("date"), starlark.StringDict{"add": starlark.NewBuiltin("date.add", addDate)}),
	}
}
