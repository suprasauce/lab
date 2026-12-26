package scripting

import (
	"context"
	"testing"
)

func TestSimulationsUseTheirOwnCallbacks(t *testing.T) {
	script, err := LoadSource("callbacks.star", `
def run(ctx):
    ctx.state["count"] = 0
    simulate("2026-08-15", "2026-08-15", on_candle=first)
    if ctx.state["count"] != 375:
        fail("first callback did not finish")
    simulate("2026-08-15", "2026-08-15", on_candle=second)
    if ctx.state["count"] != 1125:
        fail("second simulation used the wrong callback")
    if ctx.tick_time != None or ctx.tick_date != None:
        fail("simulation context leaked into run")

def first(ctx):
    ctx.state["count"] += 1

def second(ctx):
    ctx.state["count"] += 2
`)
	if err != nil {
		t.Fatal(err)
	}
	f := newFixture(t)
	result, err := script.Run(context.Background(), f.engine)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Simulations) != 2 || result.Simulations[0] == result.Simulations[1] {
		t.Fatal("simulations did not have separate results")
	}
}
