package scripting

import (
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"go.starlark.net/starlark"
	"optionsbacktest/engine"
	"optionsbacktest/internal/enginetest"
)

func TestInstrumentGet(t *testing.T) {
	e, mock := enginetest.NewMock(t)
	location, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 1, 5, 9, 15, 0, 0, location)
	mock.ExpectQuery("FROM lab.underlying_candles").WithArgs(int64(1), "1m", at).WillReturnRows(sqlmock.NewRows(candleColumns()).AddRow(candleRow(at, 2250000)...))
	symbol := "NIFTY-20260127-22600-CE"
	mock.ExpectQuery("FROM lab.underlyings").WithArgs(symbol).WillReturnRows(sqlmock.NewRows([]string{"id", "symbol"}))
	mock.ExpectQuery("FROM lab.option_contracts").WithArgs(symbol).WillReturnRows(sqlmock.NewRows([]string{"id", "underlying_id", "expiry_id", "expiry", "strike", "option_type", "underlying_symbol", "lot_size"}).AddRow(101, 1, 9, time.Date(2026, 1, 27, 0, 0, 0, 0, time.UTC), 2260000, "CALL", "NIFTY", 65))
	mock.ExpectQuery("FROM lab.underlyings").WithArgs("NIFTY").WillReturnRows(sqlmock.NewRows([]string{"id", "symbol"}).AddRow(1, "NIFTY"))
	// Resolve each symbol once. Attribute reads must not trigger additional queries.
	script, err := LoadSource("instrument.star", `
def run(ctx):
    if hasattr(instrument, "get_lot_size"):
        fail("obsolete lot size function")
    simulate("2026-01-05", "2026-01-05", on_candle=check)

def check(ctx):
    if ctx.tick_time != "09:15":
        return
    option = instrument.get("NIFTY-20260127-22600-CE")
    spot = instrument.get(tradingsymbol="NIFTY")
    if (option.trading_symbol, option.lot_size, option.is_option) != ("NIFTY-20260127-22600-CE", 65, True):
        fail("incorrect option metadata")
    if (spot.trading_symbol, spot.lot_size, spot.is_option) != ("NIFTY", 1, False):
        fail("incorrect underlying metadata")
`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := script.Run(t.Context(), e); err != nil {
		t.Fatal(err)
	}
}

func TestInstrumentIsReadOnly(t *testing.T) {
	e, mock := enginetest.NewMock(t)
	at := time.Date(2026, 1, 5, 9, 15, 0, 0, time.FixedZone("IST", 19800))
	expectSession(mock, at)
	mock.ExpectQuery("FROM lab.underlyings").WithArgs("NIFTY").WillReturnRows(sqlmock.NewRows([]string{"id", "symbol"}).AddRow(1, "NIFTY"))
	asset, err := evalAtTick(t, e, at, `instrument.get("NIFTY")`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = starlark.ExecFile(&starlark.Thread{}, "readonly.star", "asset.lot_size = 99", starlark.StringDict{"asset": asset})
	if err == nil {
		t.Fatal("instrument metadata was writable")
	}
}

func TestMarketDataBindingErrors(t *testing.T) {
	for _, name := range []string{"instrument.get", "chart.get_candle"} {
		for _, args := range []string{"()", "(123)"} {
			_, err := starlark.Eval(newStrategyThread("test", positionContext()), "test.star", name+args, scriptBuiltins())
			if err == nil || !strings.Contains(err.Error(), name) {
				t.Fatalf("%s%s: expected argument error, got %v", name, args, err)
			}
		}
		for _, thread := range []*starlark.Thread{
			{Name: "load"},
			newStrategyThread("run", &strategyContext{running: true, execution: &engine.Execution{}}),
			newStrategyThread("no execution", &strategyContext{}),
		} {
			_, err := starlark.Eval(thread, "test.star", name+`("NIFTY")`, scriptBuiltins())
			if err == nil || !strings.Contains(err.Error(), name+" is only available during on_candle") {
				t.Fatalf("%s during %s: expected callback restriction, got %v", name, thread.Name, err)
			}
		}
	}
}
