package engine

import (
	"optionsbacktest/models"
	"testing"
	"time"
)

func TestPnLHistoryChangesOnly(t *testing.T) {
	e := executionFixture(t, nil)
	e.Time = marketTime(9, 15)
	trade := func(q int64, p models.Price) {
		t.Helper()
		if _, err := e.PlaceTrade("NIFTY", q, p); err != nil {
			t.Fatal(err)
		}
	}
	advance := func(m int) {
		t.Helper()
		if err := e.advance(marketTime(9, m)); err != nil {
			t.Fatal(err)
		}
	}
	trade(2, 10000)
	p := e.Positions[0]
	p.Candle.Close = 10000
	advance(16)
	if len(p.RealizedPnLHistory) != 0 || len(p.UnrealizedPnLHistory) != 0 {
		t.Fatal("initial zeros recorded")
	}
	p.Candle.Close = 11000
	advance(17)
	if p.UnrealizedPnLHistory[0].Value != 2000 {
		t.Fatal("incorrect mark")
	}
	trade(-1, 12000)
	trade(-1, 13000)
	if len(p.RealizedPnLHistory) != 0 {
		t.Fatal("trade recorded history before advance")
	}
	advance(18)
	advance(19)
	if len(p.RealizedPnLHistory) != 1 || p.RealizedPnLHistory[0].Value != 5000 || p.RealizedPnLHistory[0].Timestamp != marketTime(9, 18) {
		t.Fatal("partial closes not combined")
	}
	if len(p.UnrealizedPnLHistory) != 2 || p.UnrealizedPnLHistory[1].Value != 0 {
		t.Fatal("zero transition not recorded")
	}
	trade(1, 10000)
	p.Candle = &models.Candle{Timestamp: marketTime(9, 19), Close: 11000}
	advance(20)
	if len(e.Positions) != 1 || len(p.UnrealizedPnLHistory) != 3 {
		t.Fatal("reopening reset history")
	}
	trade(-1, 5000)
	advance(21)
	if len(p.RealizedPnLHistory) != 2 || p.RealizedPnLHistory[1].Value != 0 {
		t.Fatal("realized return to zero missing")
	}
}
func TestPnLHistoryMissingCandlesRetainsMarkWithoutDuplicate(t *testing.T) {
	e := executionFixture(t, map[time.Time]bool{marketTime(9, 16): true})
	e.Time = marketTime(9, 15)
	if _, err := e.PlaceTrade("NIFTY", 1, 10000); err != nil {
		t.Fatal(err)
	}
	p := e.Positions[0]
	p.Candle.Close = 11000
	for _, m := range []int{16, 17} {
		if err := e.advance(marketTime(9, m)); err != nil {
			t.Fatal(err)
		}
	}
	if len(p.UnrealizedPnLHistory) != 1 || p.UnrealizedPnLHistory[0].Value != 1000 {
		t.Fatal("unchanged mark duplicated")
	}
	other := newExecution(e.ctx, e.repo, "2")
	if err := other.advance(marketTime(9, 17)); err != nil {
		t.Fatal(err)
	}
	if len(other.Positions) != 0 {
		t.Fatal("history leaked across simulations")
	}
}
func TestPnLZeroRoundTripHasNoHistory(t *testing.T) {
	e := executionFixture(t, nil)
	e.Time = marketTime(9, 15)
	for _, q := range []int64{1, -1} {
		if _, err := e.PlaceTrade("NIFTY", q, 10000); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.advance(marketTime(9, 16)); err != nil {
		t.Fatal(err)
	}
	p := e.Positions[0]
	if len(p.RealizedPnLHistory) != 0 || len(p.UnrealizedPnLHistory) != 0 {
		t.Fatal("zero recorded")
	}
}
