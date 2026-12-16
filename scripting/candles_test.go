package scripting

import (
	"context"
	"strings"
	"testing"
)

func TestCurrentCandleAndImmediatePriceExecution(t *testing.T) {
	f := newFixture(t)
	script, err := LoadSource("immediate.star", `
def run(ctx):
    for name in ["place_trade", "get_positions", "get_candle", "get_lot_size"]:
        if name in dir(ctx) or hasattr(ctx, name):
            fail("obsolete context method", name)
    simulate(start_date="2026-08-15", end_date="2026-08-15", on_candle=on_candle)

def on_candle(ctx):
    if ctx.tick_time != "09:19":
        return
    candle = chart.get_candle("NIFTY")
    if candle.timestamp != "2026-08-15T09:19:00+05:30":
        fail("expected current-minute candle")
    if candle.open != 22530 or candle.high != 22531 or candle.low != 22529 or candle.close != 22530.5:
        fail("incorrect full OHLC")
    entry = place_trade(tradingsymbol="NIFTY", quantity=2, price=candle.open)
    if entry != "1/1" or get_positions("NIFTY")[0].quantity != 2:
        fail("entry not immediately visible")
    if chart.get_candle(tradingsymbol="NIFTY").timestamp != candle.timestamp:
        fail("trade changed the current candle timestamp")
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
