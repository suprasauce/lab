package scripting

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"optionsbacktest/internal/enginetest"
)

func TestScriptAndOpenPositionShareMarketData(t *testing.T) {
	e, mock := enginetest.NewMock(t)
	location, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 1, 5, 0, 0, 0, 0, location)
	open := day.Add(9*time.Hour + 15*time.Minute)
	expectSession(mock, open)
	// Only one instrument lookup and one candle range query for all 375 callbacks.
	mock.ExpectQuery("FROM lab.underlyings").WithArgs("NIFTY").
		WillReturnRows(sqlmock.NewRows([]string{"id", "symbol"}).AddRow(7, "NIFTY"))
	rows := sqlmock.NewRows(candleColumns())
	for i := range 375 {
		rows.AddRow(candleRow(open.Add(time.Duration(i)*time.Minute), int64(10000+i))...)
	}
	mock.ExpectQuery("FROM lab.underlying_candles").WithArgs(7, "1m", day, day.AddDate(0, 0, 30)).
		WillReturnRows(rows)
	script, err := LoadSource("cache.star", `
def run(ctx):
    simulate("2026-01-05", "2026-01-05", on_candle=trade)

def trade(ctx):
    symbol = "NIFTY"
    now = ctx.tick_date + " " + ctx.tick_time
    bars = chart.get_candles(symbol, now, now, "1m")
    if len(bars) != 1 or bars[0].volume != 0:
        fail("expected exactly the current candle")
    candle = bars[0]
    if candle.date != ctx.tick_date or candle.time != ctx.tick_time:
        fail("wrong candle for tick", ctx.tick_time)
    if ctx.tick_time == "09:15":
        place_trade(symbol, get_lot_size(symbol), candle.open)
`)
	if err != nil {
		t.Fatal(err)
	}
	result, err := script.Run(t.Context(), e)
	if err != nil {
		t.Fatal(err)
	}
	// The fixture adds 50 paise to each open for the close.
	if got := result.Simulations[0].Positions[0].UnrealizedPnL; got != 374+50 {
		t.Fatalf("unexpected final mark: %d", got)
	}
}

func TestCurrentCandleAndImmediatePriceExecution(t *testing.T) {
	f := newFixture(t)
	script, err := LoadSource("immediate.star", `
def run(ctx):
    for name in ["place_trade", "get_positions", "get_candles", "get_lot_size"]:
        if name in dir(ctx) or hasattr(ctx, name):
            fail("obsolete context method", name)
    simulate(start_date="2026-08-15", end_date="2026-08-15", on_candle=on_candle)

def on_candle(ctx):
    if ctx.tick_time != "09:19":
        return
    now = ctx.tick_date + " " + ctx.tick_time
    bars = chart.get_candles("NIFTY", ctx.tick_date + " 09:15", now, "1m")
    if len(bars) != 5 or bars[0].time != "09:15":
        fail("expected today's candles through the current tick")
    candle = bars[-1]
    if candle.date != "2026-08-15" or candle.time != "09:19":
        fail("expected current-minute candle")
    if candle.open != 22530 or candle.high != 22531 or candle.low != 22529 or candle.close != 22530.5:
        fail("incorrect full OHLC")
    entry = place_trade(tradingsymbol="NIFTY", quantity=2, price=candle.open)
    if entry != "1/1" or get_positions("NIFTY")[0].quantity != 2:
        fail("entry not immediately visible")
    current = chart.get_candles(symbol="NIFTY", from_time=now, to_time=now, interval="1m")[0]
    if current.date != candle.date or current.time != candle.time:
        fail("trade changed the current candle date or time")
    place_trade("NIFTY", -2, candle.close)
    position = get_positions("NIFTY")[0]
    if position.quantity != 0 or position.realized_pnl != 1:
        fail("exit accounting not immediately visible")
`)
	if err != nil {
		t.Fatal(err)
	}
	result, err := script.Run(context.Background(), f.engine)
	if err != nil {
		t.Fatal(err)
	}
	p := result.Simulations[0].Positions[0]
	if len(p.Trades) != 2 || p.Trades[0].Timestamp != p.Trades[1].Timestamp || p.RealizedPnL != 100 {
		t.Fatal("incorrect immediate trade ledger")
	}
}

func TestOrderPriceValidation(t *testing.T) {
	for _, call := range []string{
		`place_trade(tradingsymbol="NIFTY", quantity=1)`,
		`place_trade(tradingsymbol="NIFTY", quantity=1, price="100")`,
		`place_trade(tradingsymbol="NIFTY", quantity=1, price=-1)`,
		`place_trade(tradingsymbol="NIFTY", quantity=1, price=1e100)`,
	} {
		t.Run(call, func(t *testing.T) {
			f := newFixture(t)
			script, err := LoadSource("invalid.star", setup+"\ndef on_candle(ctx):\n    "+call+"\n")
			if err != nil {
				t.Fatal(err)
			}
			_, err = script.Run(context.Background(), f.engine)
			if err == nil || !strings.Contains(err.Error(), "price") {
				t.Fatalf("invalid price accepted: %v", err)
			}
		})
	}
}

func TestCandleRangeValidation(t *testing.T) {
	for _, tt := range []struct{ args, want string }{
		{`"NIFTY", "bad", now, "1m"`, "from_time"},
		{`"NIFTY", now, "bad", "1m"`, "to_time"},
		{`"NIFTY", now, now, "5m"`, "unsupported interval"},
		{`"NIFTY", now, "2026-08-15 09:14", "1m"`, "from_time"},
		{`"NIFTY", now, "2026-08-15 09:16", "1m"`, "current tick"},
		{`"NIFTY", "2026-07-16 23:59", now, "1m"`, "lookback"},
	} {
		script, err := LoadSource("bounds.star", `
def run(ctx):
    simulate("2026-08-15", "2026-08-15", on_candle=trade)

def trade(ctx):
    now = ctx.tick_date + " " + ctx.tick_time
    chart.get_candles(`+tt.args+`)
`)
		if err != nil {
			t.Fatal(err)
		}
		_, err = script.Run(t.Context(), newFixture(t).engine)
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("get_candles(%s): expected %q, got %v", tt.args, tt.want, err)
		}
	}
}
