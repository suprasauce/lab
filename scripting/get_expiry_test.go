package scripting

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"go.starlark.net/starlark"
	"optionsbacktest/internal/enginetest"
)

func TestGetExpiry(t *testing.T) {
	for _, tt := range []struct {
		name, expression, date, expiry, wantError string
		expiryType                                string
		offset                                    int
		missing, databaseError, running           bool
	}{
		{name: "nearest expiry after current month expired", expression: `options.get_expiry("NIFTY", "MONTHLY", 0)`, date: "2026-01-31", expiry: "2026-02-24"},
		{name: "next month from January 31", expression: `options.get_expiry(underlying="NIFTY", expiry_type="monthly", offset=1)`, date: "2026-01-31", expiry: "2026-03-30", offset: 1},
		{name: "previous expiry from February base", expression: `options.get_expiry("NIFTY", "MONTHLY", -1)`, date: "2026-01-31", expiry: "2026-01-27", offset: -1},
		{name: "before expiry", expression: `options.get_expiry("NIFTY", "MONTHLY", 0)`, date: "2026-01-05", expiry: "2026-01-27"},
		{name: "on expiry", expression: `options.get_expiry("NIFTY", "MONTHLY", 0)`, date: "2026-01-27", expiry: "2026-01-27"},
		{name: "negative offset crosses year", expression: `options.get_expiry("NIFTY", "MONTHLY", -1)`, date: "2026-01-05", expiry: "2025-12-30", offset: -1},
		{name: "unavailable offset", expression: `options.get_expiry("NIFTY", "MONTHLY", 100)`, date: "2026-01-31", offset: 100, missing: true},
		{name: "missing", expression: `options.get_expiry("NIFTY", "MONTHLY", 0)`, date: "2026-01-31", missing: true},
		{name: "database error", expression: `options.get_expiry("NIFTY", "MONTHLY", 0)`, date: "2026-01-31", databaseError: true, wantError: "database unavailable"},
		{name: "weekly", expression: `options.get_expiry("NIFTY", "WEEKLY", 0)`, expiryType: "WEEKLY", date: "2026-01-05", expiry: "2026-01-06"},
		{name: "monthly counts as weekly", expression: `options.get_expiry("NIFTY", "WEEKLY", 0)`, expiryType: "WEEKLY", date: "2026-01-26", expiry: "2026-01-27"},
		{name: "unsupported expiry type", expression: `options.get_expiry("NIFTY", "DAILY", 0)`, wantError: "not supported"},
		{name: "fractional offset", expression: `options.get_expiry("NIFTY", "MONTHLY", 0.5)`, wantError: "want int"},
		{name: "missing offset", expression: `options.get_expiry("NIFTY", "MONTHLY")`, wantError: "missing"},
		{name: "empty underlying", expression: `options.get_expiry("", "MONTHLY", 0)`, wantError: "nonempty"},
		{name: "initialization", expression: `options.get_expiry("NIFTY", "MONTHLY", 0)`, running: true, wantError: "only available during on_candle"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e, mock := enginetest.NewMock(t)
			date := tt.date
			if date == "" {
				date = "2026-01-31"
			}
			at, err := time.ParseInLocation("2006-01-02 15:04", date+" 09:30", time.FixedZone("IST", 19800))
			if err != nil {
				t.Fatal(err)
			}
			if !tt.running {
				expectSession(mock, at)
			}
			if tt.date != "" {
				kind := tt.expiryType
				if kind == "" {
					kind = "MONTHLY"
				}
				query := mock.ExpectQuery("WITH expiries AS").WithArgs("NIFTY", kind, tt.date, tt.offset)
				if tt.databaseError {
					query.WillReturnError(errors.New("database unavailable"))
				} else {
					rows := sqlmock.NewRows([]string{"expiry_date"})
					if !tt.missing {
						expiry, _ := time.ParseInLocation(time.DateOnly, tt.expiry, at.Location())
						rows.AddRow(expiry)
					}
					query.WillReturnRows(rows)
				}
			}
			var value starlark.Value
			if tt.running {
				c := &strategyContext{ctx: t.Context(), engine: e, running: true}
				value, err = starlark.Eval(newStrategyThread("test", c), "expiry.star", tt.expression, scriptBuiltins())
			} else {
				value, err = evalAtTick(t, e, at, tt.expression)
			}
			if tt.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantError) {
					t.Fatalf("error=%v; want %s", err, tt.wantError)
				}
			} else if err != nil {
				t.Fatal(err)
			} else if tt.missing {
				if value != starlark.None {
					t.Fatalf("expected None, got %v", value)
				}
			} else {
				expiry, ok := value.(*expiryValue)
				if !ok || expiry.date.Format(time.DateOnly) != tt.expiry || expiry.underlying != "NIFTY" {
					t.Fatalf("unexpected expiry: %v", value)
				}
			}
		})
	}
}
