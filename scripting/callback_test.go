package scripting

import (
	"context"
	"strings"
	"testing"
	"time"

	"optionsbacktest/spec"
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

func TestProgrammingGuideExamplesCompile(t *testing.T) {
	count := 0
	for _, topic := range spec.DocumentationTopics() {
		doc, err := spec.GetDocumentation(topic)
		if err != nil {
			t.Fatal(err)
		}
		for _, block := range strings.Split(strings.ReplaceAll(doc, "\r\n", "\n"), "```python\n")[1:] {
			source := strings.SplitN(block, "```", 2)[0]
			full := strings.Contains(source, "def run(ctx):")
			if !full {
				// API fragments assume a callback and a previously selected symbol.
				source = "def run(ctx):\n    symbol = \"NIFTY\"\n    " + strings.ReplaceAll(source, "\n", "\n    ")
			} else {
				count++
			}
			script, err := LoadSource(topic+".md", source)
			if err != nil {
				t.Fatal(err)
			}
			if full && topic == "scripting" {
				// The fixture supplies a full session 21 days before this date.
				f := newFixture(t)
				f.expiries = []time.Time{time.Date(2026, 1, 26, 0, 0, 0, 0, f.expiries[0].Location())}
				result, err := script.Run(t.Context(), f.engine)
				if err != nil {
					t.Fatal(err)
				}
				if len(result.Simulations) != 1 || len(result.Simulations[0].Positions) != 1 {
					t.Fatal("first strategy should trade one symbol in one simulation")
				}
				p := result.Simulations[0].Positions[0]
				if len(p.Trades) != 2 || p.Quantity != 0 {
					t.Fatal("first strategy should open and close a position")
				}
			}
		}
	}
	if count == 0 {
		t.Fatal("no complete strategy examples found")
	}
}
