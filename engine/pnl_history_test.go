package engine

import (
	"fmt"
	"testing"
	"time"

	"optionsbacktest/models"
)

func TestPnLHistoryRecordsAdvancesAfterTrades(t *testing.T) {
	for _, symbol := range []string{"NIFTY", "NIFTY-20260127-22600-CE"} {
		for _, direction := range []int64{1, -1} {
			t.Run(fmt.Sprintf("%s/%d", symbol, direction), func(t *testing.T) {
				e := executionFixtureWithLotSize(t, nil, 65)
				e.Time = marketTime(9, 15)
				factor := models.Price(direction)
				if symbol != "NIFTY" {
					factor *= 65
				}
				trade := func(quantity int64, price models.Price) {
					t.Helper()
					if _, err := e.PlaceTrade(symbol, quantity*direction, price); err != nil {
						t.Fatal(err)
					}
				}
				trade(2, 10000)
				p := e.Positions[0]
				if len(e.PnLHistory) != 0 {
					t.Fatal("trade should not record an advance snapshot")
				}
				check := func(minute, count int, realized, unrealized models.Price) {
					t.Helper()
					at := marketTime(9, minute)
					if err := e.advance(at); err != nil {
						t.Fatal(err)
					}
					want := models.PnLPoint{Timestamp: at, RealizedPnL: realized * factor, UnrealizedPnL: unrealized * factor}
					if len(e.PnLHistory) != count || e.PnLHistory[count-1] != want {
						t.Fatalf("history = %+v; want last point %+v (count %d)", e.PnLHistory, want, count)
					}
				}
				p.Candle.Close = 11000
				check(16, 1, 0, 2000)
				first := e.PnLHistory[0]
				trade(-1, 12000) // Realizes one unit/lot; the next advance records it.
				if len(e.PnLHistory) != 1 || e.PnLHistory[0] != first {
					t.Fatal("partial exit modified the prior snapshot")
				}
				p.Candle.Close = 11500
				check(17, 2, 2000, 1500)
				trade(-1, 13000)
				check(18, 3, 5000, 0) // Closed positions still record snapshots.
				trade(1, 12000)       // Reopening retains the same position and history.
				p.Candle.Close = 12500
				check(19, 4, 5000, 500)
				if e.PnLHistory[0] != first || len(e.Positions) != 1 {
					t.Fatal("reopening reset history or changed a prior snapshot")
				}
			})
		}
	}
}

func TestPnLHistoryRetainsMarkDuringMissingCandles(t *testing.T) {
	e := executionFixture(t, map[time.Time]bool{marketTime(9, 16): true})
	e.Time = marketTime(9, 15)
	if _, err := e.PlaceTrade("NIFTY", 1, 10000); err != nil {
		t.Fatal(err)
	}
	p := e.Positions[0]
	p.Candle.Close = 11000
	for _, minute := range []int{16, 17} {
		if err := e.advance(marketTime(9, minute)); err != nil {
			t.Fatal(err)
		}
	}
	if len(e.PnLHistory) != 2 {
		t.Fatalf("missing data skipped a snapshot: %+v", e.PnLHistory)
	}
	for i, point := range e.PnLHistory {
		if !point.Timestamp.Equal(marketTime(9, 16+i)) || point.RealizedPnL != 0 || point.UnrealizedPnL != 1000 {
			t.Fatalf("incorrect retained mark: %+v", point)
		}
	}
	other := newExecution(e.ctx, e.repo, "2")
	if err := other.advance(marketTime(9, 17)); err != nil {
		t.Fatal(err)
	}
	if len(other.Positions) != 0 || len(e.PnLHistory) != 2 || len(other.PnLHistory) != 1 || other.PnLHistory[0].RealizedPnL != 0 || other.PnLHistory[0].UnrealizedPnL != 0 {
		t.Fatal("history leaked across simulations")
	}
}

func TestSimulationPnLHistoryAggregatesAllPositions(t *testing.T) {
	e := executionFixtureWithLotSize(t, nil, 65)
	if err := e.advance(marketTime(9, 15)); err != nil {
		t.Fatal(err)
	}
	if len(e.PnLHistory) != 1 || e.PnLHistory[0] != (models.PnLPoint{Timestamp: marketTime(9, 15)}) {
		t.Fatal("empty portfolio should record one zero snapshot")
	}
	trade := func(symbol string, quantity int64, price models.Price) {
		t.Helper()
		if _, err := e.PlaceTrade(symbol, quantity, price); err != nil {
			t.Fatal(err)
		}
	}
	trade("NIFTY", 2, 10000)
	trade("NIFTY-20260127-22600-CE", -1, 20000)
	e.Positions[0].Candle.Close = 11000
	e.Positions[1].Candle.Close = 21000
	if err := e.advance(marketTime(9, 16)); err != nil {
		t.Fatal(err)
	}
	want := models.PnLPoint{Timestamp: marketTime(9, 16), UnrealizedPnL: 2000 - 65000}
	if len(e.PnLHistory) != 2 || e.PnLHistory[1] != want {
		t.Fatalf("expected one aggregate snapshot: %+v", e.PnLHistory)
	}
	trade("NIFTY", -1, 12000)
	trade("NIFTY-20260127-22600-CE", 1, 19000)
	e.Positions[0].Candle.Close = 11500
	if err := e.advance(marketTime(9, 17)); err != nil {
		t.Fatal(err)
	}
	want = models.PnLPoint{Timestamp: marketTime(9, 17), RealizedPnL: 67000, UnrealizedPnL: 1500}
	if len(e.PnLHistory) != 3 || e.PnLHistory[2] != want {
		t.Fatalf("closed position's realized P&L was lost: %+v", e.PnLHistory)
	}
	trade("NIFTY", -1, 13000)
	if err := e.advance(marketTime(9, 18)); err != nil {
		t.Fatal(err)
	}
	want = models.PnLPoint{Timestamp: marketTime(9, 18), RealizedPnL: 70000}
	if len(e.PnLHistory) != 4 || e.PnLHistory[3] != want {
		t.Fatalf("incorrect fully closed portfolio: %+v", e.PnLHistory)
	}
}
