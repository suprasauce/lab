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
	last := start.AddDate(0, 0, 30).Add(-time.Minute)
	var previous *models.Instrument
	for _, s := range []*Service{first, second} {
		mock.ExpectQuery("FROM lab.underlyings").WithArgs("NIFTY").
			WillReturnRows(sqlmock.NewRows([]string{"id", "symbol"}).AddRow(7, "NIFTY"))
		mock.ExpectQuery("FROM lab.underlying_candles").WithArgs(7, "1m", start, start.AddDate(0, 0, 30)).
			WillReturnRows(candleRows().AddRow(at.UTC(), "1m", 100, 100, 100, 100, 0).
				AddRow(last, "1m", 200, 200, 200, 200, 0))
		asset, err := s.GetInstrument("NIFTY")
		if err != nil || asset == previous {
			t.Fatalf("expected independent instrument metadata: %v", err)
		}
		previous = asset
		candle, err := s.GetCandles("NIFTY", at.UTC(), at.UTC(), models.Interval1m)
		if err != nil || len(candle) != 1 || candle[0].Close != 100 {
			t.Fatalf("first lookup: %+v, %v", candle, err)
		}
		candle[0].Close = 999
		again, err := s.GetCandles("NIFTY", at, at, models.Interval1m)
		if err != nil || len(again) != 1 || again[0].Close != 100 {
			t.Fatalf("returned snapshot changed cached data: %+v, %v", again, err)
		}
		if got, err := s.GetCandles("NIFTY", at.Add(time.Minute), at.Add(time.Minute), models.Interval1m); err != nil || len(got) != 0 {
			t.Fatalf("missing minute: %+v, %v", got, err)
		}
		if got, err := s.GetCandles("NIFTY", last, last, models.Interval1m); err != nil || len(got) != 1 || got[0].Close != 200 {
			t.Fatalf("last minute of window: %+v, %v", got, err)
		}
	}
}

func TestOptionCacheAndWindowRollover(t *testing.T) {
	s, mock := newTestService(t)
	start := time.Date(2026, 1, 5, 0, 0, 0, 0, marketLocation)
	end := start.AddDate(0, 0, 30)
	at := start.Add(10 * time.Hour)
	const symbol = "NIFTY-20260127-22600-CE"
	mock.ExpectQuery("FROM lab.underlyings").WithArgs(symbol).
		WillReturnRows(sqlmock.NewRows([]string{"id", "symbol"}))
	mock.ExpectQuery("FROM lab.option_contracts").WithArgs(symbol).
		WillReturnRows(sqlmock.NewRows([]string{"id", "underlying_id", "expiry_id", "expiry", "strike", "option_type", "underlying_symbol", "lot_size"}).
			AddRow(7, 7, 9, start.AddDate(0, 0, 22), 2260000, "CALL", "NIFTY", 65))
	mock.ExpectQuery("FROM lab.option_candles").WithArgs(7, "1m", start, end).
		WillReturnRows(candleRows().AddRow(at, "1m", 100, 100, 100, 100, 0))
	if got, err := s.GetCandles(symbol, at, at, models.Interval1m); err != nil || len(got) != 1 || got[0].Close != 100 {
		t.Fatalf("option candle: %+v, %v", got, err)
	}
	// The underlying has the same numeric ID, but an entirely empty window.
	mock.ExpectQuery("FROM lab.underlyings").WithArgs("NIFTY").WillReturnRows(sqlmock.NewRows([]string{"id", "symbol"}).AddRow(7, "NIFTY"))
	mock.ExpectQuery("FROM lab.underlying_candles").WithArgs(7, "1m", start, end).WillReturnRows(candleRows())
	for _, minute := range []time.Time{at, at.AddDate(0, 0, 6)} {
		if got, err := s.GetCandles("NIFTY", minute, minute, models.Interval1m); err != nil || len(got) != 0 {
			t.Fatalf("empty window: %+v, %v", got, err)
		}
	}
	mock.ExpectQuery("FROM lab.option_candles").WithArgs(7, "1m", end, end.AddDate(0, 0, 30)).
		WillReturnRows(candleRows().AddRow(end, "1m", 300, 300, 300, 300, 0))
	if got, err := s.GetCandles(symbol, start.AddDate(0, 0, 1), end, models.Interval1m); err != nil || len(got) != 1 || got[0].Close != 300 {
		t.Fatalf("first minute of next window: %+v, %v", got, err)
	}
	// The old window remains useful until the lookback no longer overlaps it.
	if _, err := s.GetCandles(symbol, end, end.AddDate(0, 0, 29), models.Interval1m); err != nil {
		t.Fatal(err)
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
		if _, err := s.GetCandles("NIFTY", start, start, models.Interval1m); !errors.Is(err, failure) {
			t.Fatalf("expected database error, got %v", err)
		}
	}
	if got, err := s.GetCandles("NIFTY", start, start, models.Interval1m); err != nil || len(got) != 0 {
		t.Fatalf("retry: %+v, %v", got, err)
	}
}

func TestHistoryBoundsAndWindowReuse(t *testing.T) {
	s, mock := newTestService(t)
	day := time.Date(2026, 3, 2, 0, 0, 0, 0, marketLocation)
	at := day.Add(10 * time.Hour)
	if _, err := s.GetCandles("NIFTY", at, at.Add(-time.Minute), models.Interval1m); err == nil {
		t.Fatal("accepted reversed bounds")
	}
	mock.ExpectQuery("FROM lab.underlyings").WithArgs("NIFTY").
		WillReturnRows(sqlmock.NewRows([]string{"id", "symbol"}).AddRow(7, "NIFTY"))
	mock.ExpectQuery("FROM lab.underlying_candles").WithArgs(7, "1m", day, day.AddDate(0, 0, 30)).
		WillReturnRows(candleRows().AddRow(at.UTC(), "1m", 3, 3, 3, 3, 0).
			AddRow(at.Add(2*time.Minute), "1m", 4, 4, 4, 4, 0))
	mock.ExpectQuery("FROM lab.underlying_candles").WithArgs(7, "1m", day.AddDate(0, 0, -30), day).
		WillReturnRows(candleRows().AddRow(at.AddDate(0, 0, -30), "1m", 1, 1, 1, 1, 0).
			AddRow(at.AddDate(0, 0, -29), "1m", 2, 2, 2, 2, 0))
	history, err := s.GetCandles("NIFTY", at.AddDate(0, 0, -29), at.UTC(), models.Interval1m)
	if err != nil || len(history) != 2 || history[0].Close != 2 || history[1].Close != 3 {
		t.Fatalf("wrong bounds or order: %+v %v", history, err)
	}
	past := at.AddDate(0, 0, -29)
	if got, err := s.GetCandles("NIFTY", past, past, models.Interval1m); err != nil || len(got) != 1 || got[0].Close != 2 {
		t.Fatalf("exact historical minute: %+v %v", got, err)
	}
	today, err := s.GetCandles("NIFTY", day, at.Add(time.Minute), models.Interval1m)
	if err != nil || len(today) != 1 || !today[0].Timestamp.Equal(at) {
		t.Fatalf("gap should retain the earlier bar: %+v %v", today, err)
	}
	later, err := s.GetCandles("NIFTY", at.AddDate(0, 0, -29), at.Add(2*time.Minute), models.Interval1m)
	if err != nil || len(later) != 3 || later[2].Close != 4 || len(history) != 2 {
		t.Fatalf("wrong cached range: %+v %v", later, err)
	}
}
