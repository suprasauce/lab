package scripting

import (
	"strings"
	"testing"
	"time"

	"go.starlark.net/starlark"
	"optionsbacktest/engine"
	"optionsbacktest/models"
)

func positionContext() *strategyContext {
	at := time.Date(2026, 1, 5, 9, 16, 0, 0, time.FixedZone("IST", 19800))
	return &strategyContext{execution: &engine.Execution{Time: at, Positions: []*models.Position{
		{Instrument: &models.Instrument{TradingSymbol: "CLOSED"}, SimulationID: "1", Quantity: 0, AveragePrice: 15050, RealizedPnL: 10000},
		{Instrument: &models.Instrument{TradingSymbol: "PE"}, Quantity: -75},
		{Instrument: &models.Instrument{TradingSymbol: "CE"}, SimulationID: "1", Quantity: 75, AveragePrice: 12025, UnrealizedPnL: -12345, CurrentCandle: &models.Candle{Timestamp: at, Close: 13050}},
	}}}
}

func TestGetPositions(t *testing.T) {
	c := positionContext()
	_, err := starlark.ExecFile(newStrategyThread("test", c), "positions.star", `
def check():
    positions = get_positions(tradingsymbol="CE")
    if len(positions) != 1:
        fail("incorrect symbol filter")
    closed = get_positions("CLOSED")[0]
    opened = positions[0]
    short = get_positions("PE")[0]
    if closed.simulation_id != "1" or closed.realized_pnl != 100 or closed.status != "CLOSED" or closed.quantity != 0 or closed.average_price != 150.50:
        fail("incorrect closed position")
    if opened.status != "OPEN" or opened.quantity != 75 or opened.average_price != 120.25:
        fail("incorrect open position")
    if short.quantity != -75 or short.status != "OPEN":
        fail("incorrect short position")
    for position in [opened, short, closed]:
        if hasattr(position, "candle") or hasattr(position, "current_candle"):
            fail("position exposes internal candle data")
    if get_positions("unknown") != []:
        fail("expected empty list")
    positions.clear()
    if len(get_positions("CE")) != 1:
        fail("list mutation modified execution")
check()
`, scriptBuiltins())
	if err != nil {
		t.Fatal(err)
	}
}

func TestGetPositionsErrors(t *testing.T) {
	for _, expression := range []string{
		`get_positions()`,
		`get_positions(123)`,
		`get_positions("CE")[0].unrealized_pnl`,
		`get_positions("CE")[0].entry_price`,
		`get_positions("CE")[0].exit_price`,
		`get_positions("CE")[0].quantity = 10`,
		`get_positions("CE")[0].curr_price`,
		`get_positions("CE")[0].candle`,
	} {
		_, err := starlark.ExecFile(newStrategyThread("test", positionContext()), "positions.star", expression, scriptBuiltins())
		if err == nil {
			t.Fatalf("expected error for %s", expression)
		}
	}
}

func TestTradingFunctionsRequireCallback(t *testing.T) {
	for _, thread := range []*starlark.Thread{
		{Name: "load"},
		newStrategyThread("run", &strategyContext{running: true}),
		newStrategyThread("no execution", &strategyContext{}),
	} {
		for _, call := range []string{`place_trade("NIFTY", 1, 100)`, `get_positions("NIFTY")`} {
			_, err := starlark.Eval(thread, "trading.star", call, scriptBuiltins())
			if err == nil || !strings.Contains(err.Error(), "only available during on_candle") {
				t.Fatalf("%s during %s: expected callback restriction, got %v", call, thread.Name, err)
			}
		}
	}
}
