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

func TestGetInstrumentCandleReadsRequestedMinuteOnEveryCall(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	at := time.Date(2026, 1, 5, 9, 15, 0, 0, time.UTC)
	requested := at.Add(20 * time.Second)
	service := New(t.Context(), repository.NewRepository(db, slog.Default()))
	columns := []string{"start_time", "timeframe", "open", "high", "low", "close", "volume"}
	for _, tc := range []struct {
		instrument models.Instrument
		query      string
		end        time.Time
	}{
		{models.Instrument{Underlying: &models.Underlying{ID: 7}}, "FROM lab.underlying_candles", at.Add(time.Minute)},
		{models.Instrument{Contract: &models.Option{ID: 7}}, "FROM lab.option_candles", at},
	} {
		mock.ExpectQuery(tc.query).WithArgs(7, "1m", at, tc.end).WillReturnRows(sqlmock.NewRows(columns))
		if candle, err := service.GetInstrumentCandle(&tc.instrument, requested); err != nil || candle != nil {
			t.Fatalf("missing minute: candle=%v error=%v", candle, err)
		}
		for _, price := range []models.Price{100, 200} {
			mock.ExpectQuery(tc.query).WithArgs(7, "1m", at, tc.end).
				WillReturnRows(sqlmock.NewRows(columns).AddRow(at, "1m", price, price, price, price, 0))
			if candle, err := service.GetInstrumentCandle(&tc.instrument, requested); err != nil || candle == nil || candle.Close != price {
				t.Fatalf("expected fresh price %d, candle=%v error=%v", price, candle, err)
			}
		}
	}
	next := at.Add(time.Minute)
	failure := errors.New("database unavailable")
	mock.ExpectQuery("FROM lab.underlying_candles").WithArgs(7, "1m", next, next.Add(time.Minute)).WillReturnError(failure)
	if _, err := service.GetInstrumentCandle(&models.Instrument{Underlying: &models.Underlying{ID: 7}}, next); !errors.Is(err, failure) {
		t.Fatalf("expected database error, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
