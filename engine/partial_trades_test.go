package engine

import (
	"fmt"
	"testing"

	"optionsbacktest/models"
)

func TestWeightedAveragePartialExitsAndCrossingZero(t *testing.T) {
	for _, symbol := range []string{"NIFTY", "NIFTY-20260127-22600-CE"} {
		for _, direction := range []int64{1, -1} {
			t.Run(fmt.Sprintf("%s/%d", symbol, direction), func(t *testing.T) {
				e := executionFixtureWithLotSize(t, nil, 65)
				e.Time = marketTime(9, 15)
				multiplier := models.Price(1)
				if symbol != "NIFTY" {
					multiplier = 65
				}
				steps := []struct {
					quantity     int64
					price        models.Price
					remaining    int64
					average, pnl models.Price
				}{
					{2, 10000, 2, 10000, 0},
					{1, 13000, 3, 11000, 0},
					{-1, 14000, 2, 11000, 3000},
					{-4, 12000, -2, 12000, 5000},
					{1, 10000, -1, 12000, 7000},
					{1, 11000, 0, 12000, 8000},
					{1, 9000, 1, 9000, 8000},
				}
				var original *models.Position
				for i, step := range steps {
					id, err := e.PlaceTrade(symbol, step.quantity*direction, step.price)
					if err != nil {
						t.Fatal(err)
					}
					p := e.Positions[0]
					if i == 0 {
						original = p
					}
					if len(e.Positions) != 1 || p != original {
						t.Fatal("trade created another position")
					}
					if p.Quantity != step.remaining*direction || p.AveragePrice != step.average || p.RealizedPnL != step.pnl*models.Price(direction)*multiplier {
						t.Fatalf("step %d: quantity=%d avg=%d realized=%d", i, p.Quantity, p.AveragePrice, p.RealizedPnL)
					}
					if len(p.Trades) != i+1 || id != fmt.Sprintf("1/%d", i+1) || p.Trades[i].Quantity != step.quantity*direction {
						t.Fatal("expected one full-quantity trade per call, including crossing zero")
					}
				}
			})
		}
	}
}

func TestExposureChangesPreserveCompletedCandleMarks(t *testing.T) {
	for _, direction := range []int64{1, -1} {
		e := executionFixture(t, nil)
		e.Time = marketTime(9, 15)
		if _, err := e.PlaceTrade("NIFTY", 2*direction, 10000); err != nil {
			t.Fatal(err)
		}
		p := e.Positions[0]
		p.CurrentCandle.Close = 11000
		if err := e.advance(marketTime(9, 16)); err != nil {
			t.Fatal(err)
		}
		marked := models.Price(2000 * direction)
		if p.UnrealizedPnL != marked {
			t.Fatal("incorrect completed mark")
		}
		if _, err := e.PlaceTrade("NIFTY", 2*direction, 12000); err != nil {
			t.Fatal(err)
		}
		if p.AveragePrice != 11000 || p.UnrealizedPnL != marked {
			t.Fatal("addition used unfinished Close or wrong weighted average")
		}
		if _, err := e.PlaceTrade("NIFTY", -direction, 11500); err != nil {
			t.Fatal(err)
		}
		if p.AveragePrice != 11000 || p.Quantity != 3*direction || p.RealizedPnL != models.Price(500*direction) || p.UnrealizedPnL != marked*3/4 {
			t.Fatal("partial close failed to scale remaining exposure")
		}
		if _, err := e.PlaceTrade("NIFTY", -5*direction, 13000); err != nil {
			t.Fatal(err)
		}
		if p.Quantity != -2*direction || p.AveragePrice != 13000 || p.UnrealizedPnL != 0 || p.CurrentCandle == nil {
			t.Fatal("crossing zero did not reset cost and unrealized P&L")
		}
		if err := e.advance(marketTime(9, 17)); err != nil {
			t.Fatal(err)
		}
		if p.UnrealizedPnL != (7777777-13000)*models.Price(-2*direction) {
			t.Fatal("new exposure not marked on candle completion")
		}
	}
}

func TestWeightedAverageRoundsToPaise(t *testing.T) {
	e := executionFixture(t, nil)
	e.Time = marketTime(9, 15)
	if _, err := e.PlaceTrade("NIFTY", 1, 10000); err != nil {
		t.Fatal(err)
	}
	if _, err := e.PlaceTrade("NIFTY", 1, 10001); err != nil {
		t.Fatal(err)
	}
	if e.Positions[0].AveragePrice != 10001 {
		t.Fatal("half-paise average must round to nearest paise")
	}
}
