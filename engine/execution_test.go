package engine

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"optionsbacktest/models"
	"optionsbacktest/options"
	"optionsbacktest/repository"
)

func marketTime(hour, minute int) time.Time {
	return time.Date(2026, 1, 5, hour, minute, 0, 0, marketLocation)
}

func executionFixture(t *testing.T, missing map[time.Time]bool) *Execution {
	t.Helper()
	return executionFixtureWithLotSize(t, missing, 75)
}

func executionFixtureWithLotSize(t *testing.T, missing map[time.Time]bool, lotSize int64) *Execution {
	t.Helper()
	return newExecution(t.Context(), executionRepository(t, missing, lotSize), "1")
}

func executionRepository(t *testing.T, missing map[time.Time]bool, lotSize int64) *repository.Repository {
	t.Helper()
	db := sql.OpenDB(testConnector{query: func(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
		if strings.Contains(query, "FROM lab.underlyings") {
			rows := &testRows{columns: []string{"id", "symbol"}}
			if args[0].Value == "NIFTY" {
				rows.values = []driver.Value{int64(7), "NIFTY"}
			}
			return rows, nil
		}
		if strings.Contains(query, "FROM lab.option_contracts") {
			if !strings.Contains(query, "c.tradingsymbol = $1") || len(args) != 1 {
				t.Fatalf("unexpected contract lookup: %s", query)
			}
			rows := &testRows{columns: []string{"id", "underlying_id", "expiry_id", "expiry", "strike", "option_type", "underlying_symbol", "lot_size"}}
			kind, id := "CALL", int64(101)
			switch args[0].Value {
			case "NIFTY-20260127-22600-CE":
			case "NIFTY-20260127-22600-PE":
				kind, id = "PUT", 104
			default:
				return rows, nil
			}
			rows.values = []driver.Value{id, int64(7), int64(9), time.Date(2026, 1, 27, 0, 0, 0, 0, marketLocation), int64(2260000), kind, "NIFTY", lotSize}
			return rows, nil
		}
		rows := &testRows{columns: []string{"start_time", "timeframe", "open", "high", "low", "close", "volume"}}
		start := args[2].Value.(time.Time)
		underlying := strings.Contains(query, "FROM lab.underlying_candles")
		if !underlying && !strings.Contains(query, "FROM lab.option_candles") {
			t.Fatalf("unexpected query: %s", query)
		}
		if args[1].Value != "1m" {
			t.Fatal("expected one-minute candles")
		}
		end := args[3].Value.(time.Time)

		for _, minute := range []int{15, 16, 17, 18} {
			at := marketTime(9, minute)
			if at.Before(start) {
				continue
			}
			if !at.Before(end) || missing[at] {
				continue
			}
			price := int64(10000 - (minute-15)*500)
			rows.records = append(rows.records, []driver.Value{at, "1m", price, int64(9999999), int64(1), int64(7777777), int64(0)})
		}
		return rows, nil
	}})
	t.Cleanup(func() { db.Close() })
	return repository.NewRepository(db, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestExecutionsOwnSeparateMarketDataServices(t *testing.T) {
	repo := executionRepository(t, nil, 75)
	first := newExecution(t.Context(), repo, "1")
	second := newExecution(t.Context(), repo, "2")
	if first.MarketData == nil || second.MarketData == nil || first.MarketData == second.MarketData {
		t.Fatal("expected a separate market data service for each execution")
	}
	if first.Options == nil || second.Options == nil || first.Options == second.Options {
		t.Fatal("expected a separate options service for each execution")
	}
}

func TestOptionsFollowExecutionClock(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repo := repository.NewRepository(db, slog.New(slog.DiscardHandler))
	e := newExecution(t.Context(), repo, "1")
	expiry := time.Date(2026, 1, 27, 0, 0, 0, 0, marketLocation)
	for _, at := range []time.Time{marketTime(9, 15), marketTime(9, 16)} {
		if err := e.advance(at); err != nil {
			t.Fatal(err)
		}
		mock.ExpectQuery("SELECT e.id, e.option_chain_fetched").WithArgs("NIFTY", expiry).
			WillReturnRows(sqlmock.NewRows([]string{"id", "option_chain_fetched"}).AddRow(1, true))
		if at.Equal(marketTime(9, 15)) {
			mock.ExpectQuery("FROM lab.underlyings").WithArgs("NIFTY").
				WillReturnRows(sqlmock.NewRows([]string{"id", "symbol"}).AddRow(1, "NIFTY"))
			mock.ExpectQuery("FROM lab.underlying_candles").WithArgs(int64(1), "1m", calendarDate(at), calendarDate(at).AddDate(0, 0, 30)).
				WillReturnRows(sqlmock.NewRows([]string{"start_time", "timeframe", "open", "high", "low", "close", "volume"}))
		}
		if _, err := e.Options.GetTradingSymbol("NIFTY", expiry, "CE", options.Filter{Type: "offset"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestImmediateOrderAccounting(t *testing.T) {
	for _, symbol := range []string{"NIFTY", "NIFTY-20260127-22600-CE", "NIFTY-20260127-22600-PE"} {
		for _, direction := range []int64{-1, 1} {
			quantity := 2 * direction
			if symbol != "NIFTY" {
				quantity *= 65
			}
			t.Run(symbol+"/"+strconv.FormatInt(quantity, 10), func(t *testing.T) {
				e := executionFixtureWithLotSize(t, nil, 65)
				e.Time = marketTime(9, 15)
				id, err := e.PlaceTrade(symbol, quantity, 12345)
				if err != nil {
					t.Fatal(err)
				}
				p := e.Positions[0]
				instrument := p.Instrument
				if id != p.Trades[0].ID || p.Trades[0].Price != 12345 || !p.Trades[0].Timestamp.Equal(e.Time) || p.Quantity != quantity || p.AveragePrice != 12345 {
					t.Fatal("order did not execute immediately at supplied price")
				}
				e.Time = marketTime(9, 16)
				if _, err := e.PlaceTrade(symbol, -quantity, 13000); err != nil {
					t.Fatal(err)
				}
				if p.Quantity != 0 || p.UnrealizedPnL != 0 || p.RealizedPnL != (13000-12345)*models.Price(quantity) || len(p.Trades) != 2 {
					t.Fatal("incorrect exit accounting")
				}
				if _, err := e.PlaceTrade(symbol, quantity, 12000); err != nil {
					t.Fatal(err)
				}
				if len(e.Positions) != 1 || len(p.Trades) != 3 || p.AveragePrice != 12000 || p.Instrument != instrument {
					t.Fatal("reopen did not reuse the position")
				}
				if p.Trades[0].ID == p.Trades[1].ID || p.Trades[0].SimulationID != e.ID {
					t.Fatal("incorrect trade identity")
				}
			})
		}
	}
}

func TestFinishPreservesOpenPositionAndPnL(t *testing.T) {
	e := executionFixture(t, nil)
	e.Time = marketTime(9, 15)
	if _, err := e.PlaceTrade("NIFTY", 1, 10000); err != nil {
		t.Fatal(err)
	}
	if err := e.advance(marketTime(9, 16)); err != nil {
		t.Fatal(err)
	}
	if e.Positions[0].CurrentCandle == nil {
		t.Fatal("expected a live candle before finish")
	}
	result := e.finish()
	if result.ID != e.ID || len(result.Positions) != 1 {
		t.Fatalf("unexpected simulation result: %+v", result)
	}
	p := result.Positions[0]
	if p.CurrentCandle != nil || p.Instrument.TradingSymbol != "NIFTY" || p.Quantity != 1 || len(p.Trades) != 1 {
		t.Fatalf("unexpected position after finish: %+v", p)
	}
	if len(p.PnLHistory) != 1 || p.UnrealizedPnL != 7777777-10000 || p.PnLHistory[0].UnrealizedPnL != p.UnrealizedPnL {
		t.Fatalf("unexpected P&L after finish: %+v", p)
	}
}

func TestCurrentCandleAndMissingData(t *testing.T) {
	e := executionFixture(t, map[time.Time]bool{marketTime(9, 16): true})
	e.Time = marketTime(9, 15)
	history, err := e.GetCandles("NIFTY", marketTime(9, 15), e.Time, models.Interval1m)
	if err != nil || len(history) != 1 {
		t.Fatalf("expected one candle: %v", err)
	}
	candle := history[0]
	if !candle.Timestamp.Equal(e.Time) || candle.Open != 10000 || candle.High != 9999999 || candle.Low != 1 || candle.Close != 7777777 {
		t.Fatalf("wrong current OHLC: %+v %v", candle, err)
	}
	if _, err := e.PlaceTrade("NIFTY", 1, 10000); err != nil {
		t.Fatal(err)
	}
	p := e.Positions[0]
	if err := e.advance(marketTime(9, 16)); err != nil {
		t.Fatal(err)
	}
	if p.CurrentCandle != nil || p.UnrealizedPnL != 7777777-10000 {
		t.Fatal("finished candle was not marked independently of missing current candle")
	}
	if history, err = e.GetCandles("NIFTY", marketTime(9, 15), e.Time, models.Interval1m); err != nil || len(history) != 1 || !history[0].Timestamp.Equal(marketTime(9, 15)) {
		t.Fatal("history should skip the missing minute")
	}
	if err := e.advance(marketTime(9, 17)); err != nil {
		t.Fatal(err)
	}
	if p.CurrentCandle == nil || p.UnrealizedPnL != 7777777-10000 {
		t.Fatal("missing finished candle should preserve P&L")
	}
	// A script-supplied execution price does not require a historical fill candle.
	if _, err := e.PlaceTrade("NIFTY", -1, 11000); err != nil {
		t.Fatal(err)
	}
	if p.Quantity != 0 || p.RealizedPnL != 1000 {
		t.Fatal("explicit-price exit was deferred")
	}
	if err := e.advance(marketTime(9, 17)); err != nil {
		t.Fatal(err)
	}
	if len(p.Trades) != 2 {
		t.Fatal("advance created duplicate fills")
	}
}

func TestImmediateTradeRejectsInvalidInputsWithoutRecording(t *testing.T) {
	e := executionFixture(t, nil)
	e.Time = marketTime(9, 15)
	for _, tt := range []struct {
		symbol   string
		quantity int64
		price    models.Price
	}{
		{"", 1, 100}, {"NIFTY", 0, 100}, {"NIFTY", 1, -1}, {"UNKNOWN", 1, 100},
	} {
		if _, err := e.PlaceTrade(tt.symbol, tt.quantity, tt.price); err == nil {
			t.Fatal("invalid order accepted")
		}
	}
	if len(e.Positions) != 0 {
		t.Fatal("failed order modified execution")
	}

}

func TestOptionTradeRequiresWholeLotsBeforeChangingPosition(t *testing.T) {
	const symbol = "NIFTY-20260127-22600-CE"
	for _, size := range []int64{25, 65, 75} {
		e := executionFixtureWithLotSize(t, nil, size)
		e.Time = marketTime(9, 15)
		reject := func(q int64) {
			t.Helper()
			if _, err := e.PlaceTrade(symbol, q, 11000); err == nil || !strings.Contains(err.Error(), "multiple of lot size "+strconv.FormatInt(size, 10)) {
				t.Fatalf("quantity %d, lot size %d: %v", q, size, err)
			}
		}
		reject(-1)
		reject(size + 1)
		if len(e.Positions) != 0 {
			t.Fatal("invalid entry created a position")
		}
		if id, err := e.PlaceTrade(symbol, -2*size, 10000); err != nil || id != "1/1" {
			t.Fatalf("entry: %s, %v", id, err)
		}
		p := e.Positions[0]
		reject(-size - 1)  // addition
		reject(size - 1)   // partial close
		reject(2*size + 1) // reversal
		if p.Quantity != -2*size || p.AveragePrice != 10000 || p.RealizedPnL != 0 || len(p.Trades) != 1 {
			t.Fatalf("rejected trade modified position: %+v", p)
		}
		if id, err := e.PlaceTrade(symbol, -p.Quantity, 9000); err != nil || id != "1/2" {
			t.Fatalf("close: %s, %v", id, err)
		}
		reject(1)
		if p.Quantity != 0 || p.RealizedPnL != models.Price(2000*size) || len(p.Trades) != 2 {
			t.Fatalf("incorrect closed position: %+v", p)
		}
	}
}

func TestInvalidContractLotSize(t *testing.T) {
	for _, size := range []int64{0, -1} {
		e := executionFixtureWithLotSize(t, nil, size)
		e.Time = marketTime(9, 15)
		if _, err := e.PlaceTrade("NIFTY-20260127-22600-CE", 65, 10000); err == nil || !strings.Contains(err.Error(), "invalid lot size") {
			t.Fatalf("lot size %d: %v", size, err)
		}
	}
}

func TestUnrealizedPnLWaitsUntilCandleFinishes(t *testing.T) {
	for _, quantity := range []int64{-65, 65} {
		e := executionFixtureWithLotSize(t, nil, 65)
		e.Time = marketTime(9, 15)
		symbol := "NIFTY-20260127-22600-CE"
		if _, err := e.PlaceTrade(symbol, quantity, 10000); err != nil {
			t.Fatal(err)
		}
		p := e.Positions[0]
		if p.UnrealizedPnL != 0 {
			t.Fatal("entry exposed unfinished Close in P&L")
		}
		// Deliberately make the current and previous closes different.
		p.CurrentCandle.Close = 11000
		if err := e.advance(marketTime(9, 16)); err != nil {
			t.Fatal(err)
		}
		want := models.Price(1000 * quantity)
		if p.UnrealizedPnL != want || p.CurrentCandle == nil || !p.CurrentCandle.Timestamp.Equal(marketTime(9, 16)) || p.CurrentCandle.Close != 7777777 {
			t.Fatal("P&L should use previous Close while script sees current candle")
		}
		if _, err := e.PlaceTrade(symbol, -quantity, 12000); err != nil {
			t.Fatal(err)
		}
		if p.UnrealizedPnL != 0 || p.RealizedPnL != models.Price(2000*quantity) {
			t.Fatal("immediate close accounting changed")
		}
		if _, err := e.PlaceTrade(symbol, quantity, 12000); err != nil {
			t.Fatal(err)
		}
		if p.UnrealizedPnL != 0 {
			t.Fatal("reopened position used unfinished Close")
		}
	}
}

func TestFinalSessionCandleIsMarkedAt1530(t *testing.T) {
	e := executionFixture(t, nil)
	e.Time = marketTime(15, 29)
	if _, err := e.PlaceTrade("NIFTY", 1, 10000); err != nil {
		t.Fatal(err)
	}
	p := e.Positions[0]
	p.CurrentCandle = &models.Candle{Timestamp: e.Time, Close: 11000}
	if err := e.advance(marketTime(15, 30)); err != nil {
		t.Fatal(err)
	}
	if p.UnrealizedPnL != 1000 || p.CurrentCandle != nil {
		t.Fatal("final completed candle was not marked")
	}
	if len(p.PnLHistory) != 1 || !p.PnLHistory[0].Timestamp.Equal(marketTime(15, 30)) || p.PnLHistory[0].UnrealizedPnL != 1000 {
		t.Fatal("final advance did not record the completed-candle P&L")
	}
}

func TestLotSizeUsesResolvedExpiry(t *testing.T) {
	for _, size := range []int64{25, 65, 75} {
		e := executionFixtureWithLotSize(t, nil, size)
		for _, symbol := range []string{"NIFTY-20260127-22600-CE", "NIFTY-20260127-22600-PE", "NIFTY"} {
			want := size
			if symbol == "NIFTY" {
				want = 1
			}
			asset, err := e.MarketData.GetInstrument(symbol)
			if err != nil {
				t.Fatal(err)
			}
			if got := asset.LotSize(); got != want {
				t.Fatalf("%s lot size=%d; want %d", symbol, got, want)
			}
		}
		if _, err := e.MarketData.GetInstrument("UNKNOWN"); err == nil {
			t.Fatal("unknown symbol must return an error")
		}
	}
}
