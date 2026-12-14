package scripting

import (
	"strings"
	"testing"
	"time"

	"go.starlark.net/starlark"
)

func TestOptionsNamespace(t *testing.T) {
	f, at := optionChainFixture(t)
	script, err := LoadSource("options.star", `
def run(ctx):
    for name in ["get_expiries", "get_expiry", "option_chain"]:
        if name in dir(ctx) or hasattr(ctx, name):
            fail("obsolete context method", name)
    ctx.state["filter"] = options.filter("offset", 2)
    ctx.state["expiry"] = options.get_expiries("NIFTY", "2026-01-01", "2026-01-31")[0]
    simulate("2026-01-06", "2026-01-06", on_candle=trade)
    if ctx.state["symbol"] != "NIFTY-20260127-22650-PE":
        fail("unexpected option symbol")

def trade(ctx):
    if ctx.tick_time == "09:25":
        expiry = ctx.state["expiry"]
        if expiry.get_dte(ctx.tick_date) != 21:
            fail("unexpected days to expiry")
        ctx.state["symbol"] = options.get_trading_symbol(
            expiry.underlying, expiry.date, "PE", ctx.state["filter"])
`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := script.Run(t.Context(), f.engine); err != nil {
		t.Fatalf("option selection at %v: %v", at, err)
	}
	if _, err := starlark.Eval(&starlark.Thread{}, "old.star", `filter("offset", 2)`, scriptBuiltins()); err == nil {
		t.Fatal("unqualified filter is still available")
	}
}

func TestOptionsRequireActiveStrategy(t *testing.T) {
	for _, expression := range []string{
		`options.get_expiries("NIFTY", "2026-01-01", "2026-01-31")`,
		`options.get_expiry("NIFTY", "MONTHLY", 0)`,
		`options.get_trading_symbol("NIFTY", "2026-01-27", "CE", options.filter("offset", 2))`,
	} {
		_, err := starlark.Eval(&starlark.Thread{}, "load.star", expression, scriptBuiltins())
		if err == nil || !strings.Contains(err.Error(), "only available during") {
			t.Fatalf("%s outside a backtest: %v", expression, err)
		}
	}
}

func TestFilterConstructor(t *testing.T) {
	for _, expression := range []string{
		`options.filter(type="delta", value=0.2)`,
		`options.filter(type="offset", value=2)`,
		`options.filter(type="price", value=150.50)`,
	} {
		value, err := starlark.Eval(&starlark.Thread{Name: "test"}, "test.star", expression, scriptBuiltins())
		if err != nil {
			t.Fatal(err)
		}
		filter, ok := value.(*filterValue)
		if !ok {
			t.Fatalf("unexpected value: %v", value)
		}
		filter.Freeze()
		if filter.Filter.Type == "" || filter.Value == 0 {
			t.Fatal("filter configuration was lost")
		}
	}
}

func optionChainFixture(t *testing.T) (*fixture, time.Time) {
	t.Helper()
	f := newFixture(t)
	expiry := time.Date(2026, 1, 27, 0, 0, 0, 0, time.FixedZone("IST", 19800))
	f.expiries = []time.Time{expiry}
	// The fixture supplies a trading session 21 calendar days before expiry.
	return f, expiry.AddDate(0, 0, -21).Add(9*time.Hour + 25*time.Minute)
}

func TestOptionChainArguments(t *testing.T) {
	for _, tt := range []struct{ name, expression, want string }{
		{"price TODO", `options.get_trading_symbol(underlying="NIFTY", expiry="2026-01-27", option_type="CE", filter=options.filter(type="price", value=150))`, "price selection is not implemented"},
		{"missing underlying", `options.get_trading_symbol(expiry="2026-01-27", option_type="CE", filter=options.filter(type="delta", value=0.2))`, "underlying"},
		{"missing expiry", `options.get_trading_symbol(underlying="NIFTY", option_type="CE", filter=options.filter(type="delta", value=0.2))`, "expiry"},
		{"missing option type", `options.get_trading_symbol(underlying="NIFTY", expiry="2026-01-27", filter=options.filter(type="delta", value=0.2))`, "option_type"},
		{"missing filter", `options.get_trading_symbol(underlying="NIFTY", expiry="2026-01-27", option_type="CE")`, "filter"},
		{"empty underlying", `options.get_trading_symbol(underlying="", expiry="2026-01-27", option_type="CE", filter=options.filter(type="delta", value=0.2))`, "nonempty"},
		{"invalid expiry", `options.get_trading_symbol(underlying="NIFTY", expiry="bad", option_type="CE", filter=options.filter(type="delta", value=0.2))`, "expiry:"},
		{"invalid option type", `options.get_trading_symbol(underlying="NIFTY", expiry="2026-01-27", option_type="CALL", filter=options.filter(type="delta", value=0.2))`, "expected CE or PE"},
		{"invalid filter object", `options.get_trading_symbol(underlying="NIFTY", expiry="2026-01-27", option_type="CE", filter={"type":"delta","value":0.2})`, "filter must be constructed"},
		{"invalid filter type", `options.filter(type="unknown", value=1)`, "invalid filter type"},
		{"invalid filter value", `options.filter(type="delta", value="0.2")`, "value"},
		{"missing filter value", `options.filter(type="delta")`, "value"},
		{"missing filter type", `options.filter(value=0.2)`, "type"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f, at := optionChainFixture(t)
			_, err := evalAtTick(t, f.engine, at, tt.expression)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error=%v; want %s", err, tt.want)
			}
		})
	}
}

func TestOptionChainOffsetReturnsSymbol(t *testing.T) {
	f, at := optionChainFixture(t)
	value, err := evalAtTick(t, f.engine, at,
		`options.get_trading_symbol(underlying="NIFTY", expiry="2026-01-27", option_type="PE", filter=options.filter(type="offset", value=2))`)
	if err != nil {
		t.Fatal(err)
	}
	if value != starlark.String("NIFTY-20260127-22650-PE") {
		t.Fatalf("unexpected symbol: %v", value)
	}
	if f.contractQueries != 1 {
		t.Fatal("offset selection must read the stored trading symbol")
	}
}

func TestFilterDeltaTolerance(t *testing.T) {
	for _, tt := range []struct {
		expression string
		want       *float64
	}{
		{`options.filter("delta", 0.20)`, nil},
		{`options.filter("delta", 0.20, tolerance=0.05)`, floatPointer(0.05)},
		{`options.filter("delta", 0.20, tolerance=0)`, floatPointer(0)},
	} {
		value, err := starlark.Eval(&starlark.Thread{Name: "test"}, "test.star", tt.expression, scriptBuiltins())
		if err != nil {
			t.Fatal(err)
		}
		got := value.(*filterValue).Tolerance
		if (got == nil) != (tt.want == nil) || got != nil && *got != *tt.want {
			t.Fatalf("lost tolerance: %v", value)
		}
		if got != nil && !strings.Contains(value.String(), "tolerance=") {
			t.Fatal("missing tolerance in representation")
		}
	}
	for _, expression := range []string{
		`options.filter("delta", 0.20, tolerance=-0.01)`,
		`options.filter("delta", 0.20, tolerance="0.05")`,
		`options.filter("delta", 0.20, tolerance=None)`,
		`options.filter("delta", 0.20, tolerance=float("nan"))`,
		`options.filter("delta", 0.20, tolerance=float("inf"))`,
		`options.filter("offset", 2, tolerance=0.05)`,
		`options.filter("price", 100, tolerance=0.05)`,
	} {
		if _, err := starlark.Eval(&starlark.Thread{Name: "test"}, "test.star", expression, scriptBuiltins()); err == nil {
			t.Fatalf("accepted %s", expression)
		}
	}
}

func floatPointer(value float64) *float64 { return &value }
