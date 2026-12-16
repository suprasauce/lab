package scripting

import (
	"context"
	"strings"
	"testing"
)

func TestScriptControlsSynchronousExpiryOrder(t *testing.T) {
	f := newFixture(t)
	script, err := LoadSource("simulation.star", `
def run(ctx):
    events = []
    expiries = options.get_expiries(underlying="NIFTY", start="2026-09-01", end="2026-10-31")
    if [(e.date, e.underlying) for e in expiries] != [("2026-09-29", "NIFTY"), ("2026-10-27", "NIFTY")]:
        fail("incorrect expiries")
    for expiry in reversed(expiries):
        events.append("start " + expiry.date)
        ctx.state.clear()
        ctx.state["events"] = events
        ctx.state["expiry"] = expiry
        simulate(start_date=date.add(expiry.date, -45), end_date=expiry.date, on_candle=on_candle)
        if "visited" not in ctx.state:
            fail("simulate returned before callbacks")
        events.append("done " + expiry.date)
    if events != ["start 2026-10-27", "tick 2026-10-27", "done 2026-10-27",
                  "start 2026-09-29", "tick 2026-09-29", "done 2026-09-29"]:
        fail("unexpected simulation order", events)

def on_candle(ctx):
    if "expiry" not in ctx.state:
        fail("state was cleared automatically")
    if "visited" not in ctx.state:
        ctx.state["events"].append("tick " + ctx.state["expiry"].date)
        ctx.state["visited"] = True
`)
	if err != nil {
		t.Fatal(err)
	}
	result, err := script.Run(context.Background(), f.engine)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Simulations) != 2 {
		t.Fatalf("result: %+v", result)
	}
}

func TestCallbackFailureKeepsCompletedAndPartialResults(t *testing.T) {
	script, err := LoadSource("partial.star", `
def run(ctx):
    simulate("2026-08-15", "2026-08-15", on_candle=skip)
    simulate("2026-08-15", "2026-08-15", on_candle=trade)

def skip(ctx):
    pass

def trade(ctx):
    place_trade("NIFTY", 1, 100)
    if chart.get_candle("NIFTY") == None:
        fail("missing market candle")
    fail("stop after trade")
`)
	if err != nil {
		t.Fatal(err)
	}
	result, err := script.Run(t.Context(), newFixture(t).engine)
	if err == nil || !strings.Contains(err.Error(), "stop after trade") {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result.Simulations) != 2 {
		t.Fatalf("expected both simulation results, got %+v", result)
	}
	first, partial := result.Simulations[0], result.Simulations[1]
	if first.ID != "1" || len(first.Positions) != 0 || partial.ID != "2" || len(partial.Positions) != 1 {
		t.Fatalf("unexpected results: %+v, %+v", first, partial)
	}
	p := partial.Positions[0]
	if p.CurrentCandle != nil || p.Quantity != 1 || len(p.Trades) != 1 || p.Trades[0].ID != "2/1" {
		t.Fatalf("incorrect partial position after cleanup: %+v", p)
	}
}

func TestSimulateUnavailableDuringLoad(t *testing.T) {
	_, err := LoadSource("load.star", `
def trade(ctx):
    pass

simulate("2026-08-15", "2026-08-15", on_candle=trade)

def run(ctx):
    pass
`)
	if err == nil || !strings.Contains(err.Error(), "simulate is only available during run") {
		t.Fatalf("unexpected load error: %v", err)
	}
}

func TestSimulationAPIErrors(t *testing.T) {
	for _, tt := range []struct{ name, body, callback, want string }{
		{"removed context method", `ctx.simulate("2026-08-15", "2026-08-15", on_candle=on_candle)`, "pass", "no .simulate"},
		{"missing callback", `simulate(start_date="2026-08-15", end_date="2026-09-29")`, "pass", "on_candle"},
		{"invalid callback", `simulate(start_date="2026-08-15", end_date="2026-09-29", on_candle=123)`, "pass", "on_candle"},
		{"invalid start", `options.get_expiries(underlying="NIFTY", start="bad", end="2026-10-31")`, "pass", "start:"},
		{"invalid end", `options.get_expiries(underlying="NIFTY", start="2026-09-01", end="bad")`, "pass", "end:"},
		{"reversed range", `options.get_expiries(underlying="NIFTY", start="2026-10-31", end="2026-09-01")`, "pass", "must not be after"},
		{"invalid simulation start", `simulate(start_date="bad", end_date="2026-09-29", on_candle=on_candle)`, "pass", "start_date:"},
		{"invalid simulation end", `simulate(start_date="2026-08-15", end_date="bad", on_candle=on_candle)`, "pass", "end_date:"},
		{"reversed simulation range", `simulate(start_date="2026-09-29", end_date="2026-08-15", on_candle=on_candle)`, "pass", "must not be after"},
		{"callback failure", `simulate(start_date="2026-08-15", end_date="2026-09-29", on_candle=on_candle)`, `fail("callback failed")`, "callback failed"},
		{"nested simulation", `simulate(start_date="2026-08-15", end_date="2026-09-29", on_candle=on_candle)`, `simulate("2026-08-15", "2026-08-15", on_candle=on_candle)`, "simulate is only available during run outside a simulation"},
		{"late discovery", `simulate(start_date="2026-08-15", end_date="2026-09-29", on_candle=on_candle)`, `options.get_expiries(underlying="NIFTY", start="2026-09-01", end="2026-10-31")`, "get_expiries is only available during run outside a simulation"},
		{"early symbol selection", `options.get_trading_symbol("NIFTY", "2026-01-27", "PE", options.filter("offset", 2))`, "pass", "options.get_trading_symbol is only available during on_candle"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			source := "def run(ctx):\n    " + tt.body + "\ndef on_candle(ctx):\n    " + tt.callback + "\n"
			script, err := LoadSource("error.star", source)
			if err != nil {
				t.Fatal(err)
			}
			_, err = script.Run(context.Background(), f.engine)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error %v, want %s", err, tt.want)
			}
		})
	}
}

func TestEmptyExpiryDiscovery(t *testing.T) {
	f := newFixture(t)
	f.expiries = nil
	script, err := LoadSource("empty.star", setup+"\ndef on_candle(ctx):\n    fail('unexpected callback')\n")
	if err != nil {
		t.Fatal(err)
	}
	result, err := script.Run(context.Background(), f.engine)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Simulations) != 0 {
		t.Fatal("simulated an unrequested expiry")
	}
}

func TestStatePersistsAcrossExpiriesButNotBacktests(t *testing.T) {
	script, err := LoadSource("state.star", `
def run(ctx):
    if len(ctx.state) != 0:
        fail("new backtest inherited script state")
    ctx.state["expiry_count"] = 0
    for expiry in options.get_expiries(underlying="NIFTY", start="2026-09-01", end="2026-10-31"):
        ctx.state["expiry"] = expiry
        simulate(start_date=date.add(expiry.date, -45), end_date=expiry.date, on_candle=on_candle)
    if ctx.state["expiry_count"] != 2:
        fail("state did not persist across expiries")

def on_candle(ctx):
    if ctx.state["expiry"].get_dte(ctx.tick_date) == 45 and ctx.tick_time == "09:15":
        ctx.state["expiry_count"] += 1
`)
	if err != nil {
		t.Fatal(err)
	}
	for run := 0; run < 2; run++ {
		f := newFixture(t)
		if _, err := script.Run(context.Background(), f.engine); err != nil {
			t.Fatal(err)
		}
	}
}

func TestStateClearInRunAndCallback(t *testing.T) {
	script, err := LoadSource("clear.star", `
def run(ctx):
    if "clear_state" in dir(ctx) or hasattr(ctx, "clear_state"):
        fail("ctx.clear_state is still exposed")
    saved = ctx.state
    ctx.state["temporary"] = {"nested": [1, 2]}
    ctx.state.clear()
    if saved or ctx.state:
        fail("run did not clear state in place")

    saved["pending"] = True
    simulate("2026-08-15", "2026-08-15", on_candle=trade)
    if saved != {"cleared": True}:
        fail("callback did not update the original dictionary")

def trade(ctx):
    if ctx.tick_time == "09:15":
        if not ctx.state["pending"]:
            fail("callback did not receive the original dictionary")
        ctx.state.clear()
        ctx.state["cleared"] = True
`)
	if err != nil {
		t.Fatal(err)
	}
	f := newFixture(t)
	if _, err := script.Run(context.Background(), f.engine); err != nil {
		t.Fatal(err)
	}
}

func TestSimulationIDsRestartPerBacktest(t *testing.T) {
	script, err := LoadSource("ids.star", `
def run(ctx):
    expiry = options.get_expiries(underlying="NIFTY", start="2026-09-01", end="2026-10-31")[0]
    simulate(start_date=date.add(expiry.date, -45), end_date=expiry.date, on_candle=on_candle)
    simulate(start_date=date.add(expiry.date, -45), end_date=expiry.date, on_candle=on_candle)

def on_candle(ctx):
    pass
`)
	if err != nil {
		t.Fatal(err)
	}
	for run := 0; run < 2; run++ {
		f := newFixture(t)
		result, err := script.Run(context.Background(), f.engine)
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Simulations) != 2 || result.Simulations[0].ID != "1" || result.Simulations[1].ID != "2" || result.Simulations[0] == result.Simulations[1] {
			t.Fatalf("simulation IDs or state leaked: %+v", result.Simulations)
		}
	}
}

func TestSimulateFromHelperAcrossConcurrentBacktests(t *testing.T) {
	script, err := LoadSource("range.star", `
def run(ctx):
    if "simulate" in dir(ctx):
        fail("simulate still listed on ctx")
    ctx.state["ticks"] = 0
    if simulate_day("2026-08-15") != None:
        fail("expected simulate to return None")
    if ctx.state["ticks"] != 375:
        fail("expected one full session")

def simulate_day(day):
    return simulate(day, day, on_candle=on_candle)

def on_candle(ctx):
    if ctx.tick_date != "2026-08-15":
        fail("outside requested range")
    ctx.state["ticks"] += 1
`)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"first", "second"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			result, err := script.Run(context.Background(), f.engine)
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Simulations) != 1 || result.Simulations[0].ID != "1" {
				t.Fatalf("expected one independent simulation, got %+v", result.Simulations)
			}
		})
	}
}
