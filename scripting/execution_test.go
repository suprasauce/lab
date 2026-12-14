package scripting

import (
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"go.starlark.net/starlark"

	"optionsbacktest/engine"
)

func expectSession(mock sqlmock.Sqlmock, at time.Time) {
	mock.ExpectQuery("FROM lab.underlying_candles").
		WillReturnRows(sqlmock.NewRows(candleColumns()).AddRow(candleRow(at, 2253000)...))
}

// Evaluate a script expression at a real simulation tick, with execution-owned services.
func evalAtTick(t *testing.T, e *engine.Engine, at time.Time, expression string) (starlark.Value, error) {
	t.Helper()
	var value starlark.Value
	var evalErr error
	_, err := e.Simulate(t.Context(), "1", at, at, func(execution *engine.Execution) error {
		if execution.Time.Equal(at) {
			c := &strategyContext{ctx: t.Context(), engine: e, execution: execution}
			globals := scriptBuiltins()
			globals["ctx"] = c
			value, evalErr = starlark.Eval(newStrategyThread("test", c), "test.star", expression, globals)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if value == nil && evalErr == nil {
		t.Fatalf("simulation never reached %s", at)
	}
	return value, evalErr
}
