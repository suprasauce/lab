package scripting

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"optionsbacktest/engine"
)

func TestSimulationsUseTheirOwnCallbacks(t *testing.T) {
	script, err := LoadSource("callbacks.star", `
def run(ctx):
    ctx.state["count"] = 0
    ctx.simulate("2026-08-15", "2026-08-15", on_candle=first)
    if ctx.state["count"] != 375:
        fail("first callback did not finish")
    ctx.simulate("2026-08-15", "2026-08-15", on_candle=second)
    if ctx.state["count"] != 1125:
        fail("second simulation used the wrong callback")
    if ctx.time != None or ctx.date != None:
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
	result, err := script.Run(context.Background(), engine.NewEngine(f.repo))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Executions) != 2 || result.Executions[0] == result.Executions[1] {
		t.Fatal("simulations did not have separate executions")
	}
}

func TestProgrammingGuideExamplesCompile(t *testing.T) {
	paths, err := filepath.Glob("../spec/documentation/*.md")
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, path := range paths {
		doc, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, block := range strings.Split(strings.ReplaceAll(string(doc), "\r\n", "\n"), "```python\n")[1:] {
			source := strings.SplitN(block, "```", 2)[0]
			if !strings.Contains(source, "def run(ctx):") {
				continue
			}
			count++
			if _, err := LoadSource(path, source); err != nil {
				t.Fatal(err)
			}
		}
	}
	if count == 0 {
		t.Fatal("no complete strategy examples found")
	}
}
