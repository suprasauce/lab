package engine

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"optionsbacktest/models"
	"optionsbacktest/repository"
)

func TestDailyCandleCacheSharedByAdvanceScriptAndTrade(t *testing.T) {
	for _, underlying := range []bool{true, false} {
		for _, missing := range []bool{true, false} {
			t.Run(fmtCacheCase(underlying, missing), func(t *testing.T) {
				db, mock, err := sqlmock.New()
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()
				repo := repository.NewRepository(db, slog.New(slog.NewTextHandler(io.Discard, nil)))
				asset := &instrument{TradingSymbol: "symbol"}
				table := "FROM lab.option_candles"
				if underlying {
					asset.Underlying = &models.Underlying{ID: 1}
					table = "FROM lab.underlying_candles"
				} else {
					asset.Contract = &models.Option{ID: 1, LotSize: 75}
				}
				e := newExecution(context.Background(), repo, "1")
				e.instruments = map[string]*instrument{"symbol": asset}
				at := marketTime(9, 15)
				expect := func(at time.Time, absent, emptyDay bool) {
					day := calendarDate(at)
					end := day.AddDate(0, 0, 1)
					if !underlying {
						end = end.Add(-time.Microsecond)
					}
					rows := sqlmock.NewRows([]string{"start_time", "timeframe", "open", "high", "low", "close", "volume"})
					if !absent && !emptyDay {
						rows.AddRow(at.In(time.UTC), "1m", 10000, 11000, 9000, 10500, 0)
					}
					if !emptyDay {
						rows.AddRow(at.Add(time.Minute).In(time.UTC), "1m", 10000, 11000, 9000, 10500, 0)
					}
					mock.ExpectQuery(table).WithArgs(int64(1), "1m", day, end).WillReturnRows(rows)
				}
				if err := e.advance(at); err != nil {
					t.Fatal(err)
				}
				expect(at, missing, false)
				first, err := e.GetCandle("symbol")
				if err != nil || (first == nil) != missing {
					t.Fatalf("candle=%v error=%v", first, err)
				}
				for range 3 {
					got, err := e.GetCandle("symbol")
					if err != nil || got != first {
						t.Fatalf("cache not reused: %v %v", got, err)
					}
				}
				// Opening and reopening must reuse the current day's loaded candles.
				for _, quantity := range []int64{1, -1, 1} {
					if _, err := e.PlaceTrade("symbol", quantity, 10000); err != nil {
						t.Fatal(err)
					}
				}
				next := at.Add(time.Minute)
				if err := e.advance(next); err != nil {
					t.Fatal(err)
				}
				got, err := e.GetCandle("symbol")
				if err != nil || got == nil || !got.Timestamp.Equal(next) || got == first {
					t.Fatalf("cache did not advance: %v %v", got, err)
				}
				multiplier := models.Price(1)
				if !underlying {
					multiplier = 75
				}
				wantPnL := models.Price(500) * multiplier
				if missing {
					wantPnL = 0
				}
				if e.Positions[0].UnrealizedPnL != wantPnL {
					t.Fatal("completed-candle P&L changed")
				}
				// Another execution must not inherit this execution's cache.
				other := newExecution(context.Background(), repo, "2")
				other.instruments = e.instruments
				if err := other.advance(next); err != nil {
					t.Fatal(err)
				}
				expect(at, missing, false)
				if _, err := other.GetCandle("symbol"); err != nil {
					t.Fatal(err)
				}
				// Crossing a session boundary evicts the previous day's entries.
				tomorrow := at.AddDate(0, 0, 1)
				expect(tomorrow, true, true)
				if err := e.advance(tomorrow); err != nil {
					t.Fatal(err)
				}
				if got, err := e.GetCandle("symbol"); err != nil || got != nil {
					t.Fatal("stale candle crossed sessions")
				}
				// An entirely empty day is cached across subsequent minutes.
				if err := e.advance(tomorrow.Add(time.Minute)); err != nil {
					t.Fatal(err)
				}
				if got, err := e.GetCandle("symbol"); err != nil || got != nil {
					t.Fatal("empty day was not cached")
				}

				if err := mock.ExpectationsWereMet(); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func fmtCacheCase(underlying, missing bool) string {
	name := "option"
	if underlying {
		name = "underlying"
	}
	if missing {
		name += "/missing"
	} else {
		name += "/present"
	}
	return name
}

func TestCurrentCandleCacheDoesNotCacheDatabaseErrors(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	e := newExecution(context.Background(), repository.NewRepository(db, slog.Default()), "1")
	e.instruments = map[string]*instrument{"NIFTY": {TradingSymbol: "NIFTY", Underlying: &models.Underlying{ID: 1}}}
	failure := errors.New("database unavailable")
	mock.ExpectQuery("FROM lab.underlying_candles").WillReturnError(failure)
	if _, err := e.GetCandle("NIFTY"); !errors.Is(err, failure) {
		t.Fatalf("error=%v", err)
	}
	mock.ExpectQuery("FROM lab.underlying_candles").WillReturnRows(sqlmock.NewRows([]string{"start_time", "timeframe", "open", "high", "low", "close", "volume"}))
	if candle, err := e.GetCandle("NIFTY"); err != nil || candle != nil {
		t.Fatalf("retry failed: %v %v", candle, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
