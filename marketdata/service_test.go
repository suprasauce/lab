package marketdata

import (
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"optionsbacktest/models"
	"optionsbacktest/repository"
)

func newTestService(t *testing.T) (*Service, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		db.Close()
	})
	return New(t.Context(), repository.NewRepository(db, slog.Default())), mock
}

func candleRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"start_time", "timeframe", "open", "high", "low", "close", "volume"})
}

func TestInstrumentAndCandleReuseWithinExecution(t *testing.T) {
	first, mock := newTestService(t)
	second := New(t.Context(), first.repo)
	start := time.Date(2026, 1, 5, 0, 0, 0, 0, marketLocation)
	at := start.Add(9*time.Hour + 15*time.Minute)
	last := start.AddDate(0, 0, 7).Add(-time.Minute)
	var previous *models.Instrument
	for _, s := range []*Service{first, second} {
		mock.ExpectQuery("FROM lab.underlyings").WithArgs("NIFTY").
			WillReturnRows(sqlmock.NewRows([]string{"id", "symbol"}).AddRow(7, "NIFTY"))
		mock.ExpectQuery("FROM lab.underlying_candles").WithArgs(7, "1m", start, start.AddDate(0, 0, 7)).
			WillReturnRows(candleRows().AddRow(at.UTC(), "1m", 100, 100, 100, 100, 0).
				AddRow(last, "1m", 200, 200, 200, 200, 0))
		asset, err := s.GetInstrument("NIFTY")
		if err != nil || asset == previous {
			t.Fatalf("expected independent instrument metadata: %v", err)
		}
		previous = asset
		candle, err := s.GetCandle("NIFTY", at.Add(20*time.Second).UTC())
		if err != nil || candle == nil || candle.Close != 100 {
			t.Fatalf("first lookup: %+v, %v", candle, err)
		}
		candle.Close = 999
		again, err := s.GetInstrumentCandle(asset, at)
		if err != nil || again == nil || again.Close != 100 {
			t.Fatalf("returned snapshot changed cached data: %+v, %v", again, err)
		}
		if got, err := s.GetCandle("NIFTY", at.Add(time.Minute)); err != nil || got != nil {
			t.Fatalf("missing minute: %+v, %v", got, err)
		}
		if got, err := s.GetCandle("NIFTY", last); err != nil || got == nil || got.Close != 200 {
			t.Fatalf("last minute of window: %+v, %v", got, err)
		}
	}
}

func TestOptionCacheAndWindowRollover(t *testing.T) {
	s, mock := newTestService(t)
	start := time.Date(2026, 1, 5, 0, 0, 0, 0, marketLocation)
	end := start.AddDate(0, 0, 7)
	at := start.Add(10 * time.Hour)
	const symbol = "NIFTY-20260127-22600-CE"
	mock.ExpectQuery("FROM lab.underlyings").WithArgs(symbol).
		WillReturnRows(sqlmock.NewRows([]string{"id", "symbol"}))
	mock.ExpectQuery("FROM lab.option_contracts").WithArgs(symbol).
		WillReturnRows(sqlmock.NewRows([]string{"id", "underlying_id", "expiry_id", "expiry", "strike", "option_type", "underlying_symbol", "lot_size"}).
			AddRow(7, 7, 9, start.AddDate(0, 0, 22), 2260000, "CALL", "NIFTY", 65))
	mock.ExpectQuery("FROM lab.option_candles").WithArgs(7, "1m", start, end.Add(-time.Microsecond)).
		WillReturnRows(candleRows().AddRow(at, "1m", 100, 100, 100, 100, 0))
	if got, err := s.GetCandle(symbol, at); err != nil || got == nil || got.Close != 100 {
		t.Fatalf("option candle: %+v, %v", got, err)
	}
	// The underlying has the same numeric ID, but an entirely empty window.
	spot := &models.Instrument{Underlying: &models.Underlying{ID: 7}}
	mock.ExpectQuery("FROM lab.underlying_candles").WithArgs(7, "1m", start, end).WillReturnRows(candleRows())
	for _, minute := range []time.Time{at, at.AddDate(0, 0, 6)} {
		if got, err := s.GetInstrumentCandle(spot, minute); err != nil || got != nil {
			t.Fatalf("empty window: %+v, %v", got, err)
		}
	}
	mock.ExpectQuery("FROM lab.option_candles").WithArgs(7, "1m", end, end.AddDate(0, 0, 7).Add(-time.Microsecond)).
		WillReturnRows(candleRows().AddRow(end, "1m", 300, 300, 300, 300, 0))
	if got, err := s.GetCandle(symbol, end); err != nil || got == nil || got.Close != 300 {
		t.Fatalf("first minute of next window: %+v, %v", got, err)
	}
	if len(s.cache.windows) != 1 {
		t.Fatal("expired window for inactive underlying was retained")
	}
}

func TestMarketDataErrorsAreRetried(t *testing.T) {
	s, mock := newTestService(t)
	start := time.Date(2026, 1, 5, 0, 0, 0, 0, marketLocation)
	failure := errors.New("database unavailable")
	mock.ExpectQuery("FROM lab.underlyings").WithArgs("NIFTY").WillReturnError(failure)
	mock.ExpectQuery("FROM lab.underlyings").WithArgs("NIFTY").
		WillReturnRows(sqlmock.NewRows([]string{"id", "symbol"}).AddRow(7, "NIFTY"))
	mock.ExpectQuery("FROM lab.underlying_candles").WillReturnError(failure)
	mock.ExpectQuery("FROM lab.underlying_candles").WillReturnRows(candleRows())
	for range 2 {
		if _, err := s.GetCandle("NIFTY", start); !errors.Is(err, failure) {
			t.Fatalf("expected database error, got %v", err)
		}
	}
	if got, err := s.GetCandle("NIFTY", start); err != nil || got != nil {
		t.Fatalf("retry: %+v, %v", got, err)
	}
}
