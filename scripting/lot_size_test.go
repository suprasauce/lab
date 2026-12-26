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

func optionLotSizeFixture(t *testing.T) (*engine.Engine, sqlmock.Sqlmock) {
	t.Helper()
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
	return e, mock
}

func TestGetLotSize(t *testing.T) {
	e, mock := optionLotSizeFixture(t)
	mock.ExpectQuery("FROM lab.underlyings").WithArgs("NIFTY").WillReturnRows(sqlmock.NewRows([]string{"id", "symbol"}).AddRow(1, "NIFTY"))
	// Resolve each symbol once, without a position or candle query.
	script, err := LoadSource("lot_size.star", `
def run(ctx):
    simulate("2026-01-05", "2026-01-05", on_candle=check)

def check(ctx):
    if ctx.tick_time != "09:15":
        return
    symbol = "NIFTY-20260127-22600-CE"
    if get_lot_size(symbol) != 65 or get_lot_size(tradingsymbol=symbol) != 65:
        fail("incorrect option lot size")
    if get_lot_size("NIFTY") != 1:
        fail("incorrect underlying lot size")
`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := script.Run(t.Context(), e); err != nil {
		t.Fatal(err)
	}
}

func TestPlaceTradeRejectsFractionalLotBeforeFetchingCandles(t *testing.T) {
	e, _ := optionLotSizeFixture(t)
	script, err := LoadSource("invalid_units.star", `
def run(ctx):
    simulate("2026-01-05", "2026-01-05", on_candle=trade)

def trade(ctx):
    place_trade("NIFTY-20260127-22600-CE", -2, 100)
`)
	if err != nil {
		t.Fatal(err)
	}
	result, err := script.Run(t.Context(), e)
	if err == nil || !strings.Contains(err.Error(), "multiple of lot size 65") {
		t.Fatalf("expected a lot-size error, got %v", err)
	}
	if len(result.Simulations) != 1 || len(result.Simulations[0].Positions) != 0 {
		t.Fatal("rejected trade created a position")
	}
}

func TestInstrumentNamespaceRemoved(t *testing.T) {
	if _, ok := scriptBuiltins()["instrument"]; ok {
		t.Fatal("instrument namespace is still exposed")
	}
}

func TestMarketDataBindingErrors(t *testing.T) {
	for _, name := range []string{"get_lot_size", "chart.get_candles"} {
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
