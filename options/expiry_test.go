package options

import (
	"log/slog"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"optionsbacktest/marketdata"
	"optionsbacktest/repository"
)

func TestGetExpiryFollowsSimulationDate(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repo := repository.NewRepository(db, slog.New(slog.DiscardHandler))
	clock := &testClock{}
	service := NewOptionsService(t.Context(), repo, clock, marketdata.New(t.Context(), repo))
	january := time.Date(2026, 1, 27, 0, 0, 0, 0, marketLocation)
	february := time.Date(2026, 2, 24, 0, 0, 0, 0, marketLocation)
	for day, want := range []time.Time{january, february} {
		clock.at = january.AddDate(0, 0, day).Add(9*time.Hour + 15*time.Minute)
		mock.ExpectQuery("WITH expiries AS").
			WithArgs("NIFTY", "MONTHLY", clock.at.Format(time.DateOnly), 0).
			WillReturnRows(sqlmock.NewRows([]string{"expiry_date"}).AddRow(want))
		got, err := service.GetExpiry("NIFTY", "MONTHLY", 0)
		if err != nil || got == nil || !got.Equal(want) {
			t.Fatalf("at %v: got %v, %v; want %v", clock.at, got, err, want)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
