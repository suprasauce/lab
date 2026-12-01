package repository

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestGetExpiriesWithTypeFilter(t *testing.T) {
	for _, kind := range []string{"", "MONTHLY", "WEEKLY"} {
		t.Run("type="+kind, func(t *testing.T) {
			db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
			end := start.AddDate(0, 6, 0).AddDate(0, 0, -1)
			expiry := time.Date(2026, 1, 27, 0, 0, 0, 0, time.UTC)
			mock.ExpectQuery(queryGetExpiries).WithArgs(int64(1), start, end, kind).WillReturnRows(sqlmock.NewRows([]string{"expiry_date"}).AddRow(expiry)).RowsWillBeClosed()
			values, err := NewRepository(db, slog.New(slog.NewTextHandler(io.Discard, nil))).GetExpiries(context.Background(), 1, start, end, kind)
			if err != nil || len(values) != 1 || !values[0].Equal(expiry) {
				t.Fatalf("expiries=%v error=%v", values, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
