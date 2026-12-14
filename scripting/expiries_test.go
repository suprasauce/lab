package scripting

import (
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"go.starlark.net/starlark"

	"optionsbacktest/internal/enginetest"
)

func TestGetExpiriesOptionalType(t *testing.T) {
	for _, tt := range []struct {
		name, argument, want string
		invalid              bool
	}{
		{name: "omitted"},
		{name: "monthly", argument: `, expiry_type="MONTHLY"`, want: "MONTHLY"},
		{name: "weekly lowercase", argument: `, expiry_type="weekly"`, want: "WEEKLY"},
		{name: "positional", argument: `, "MONTHLY"`, want: "MONTHLY"},
		{name: "unsupported", argument: `, expiry_type="DAILY"`, invalid: true},
		{name: "wrong type", argument: `, expiry_type=1`, invalid: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e, mock := enginetest.NewMock(t)
			if !tt.invalid {
				start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
				end := time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC)
				mock.ExpectQuery("FROM lab.underlyings").WithArgs("NIFTY").
					WillReturnRows(sqlmock.NewRows([]string{"id", "symbol"}).AddRow(7, "NIFTY"))
				mock.ExpectQuery("FROM lab.option_expiry").WithArgs(int64(7), start, end, tt.want).
					WillReturnRows(sqlmock.NewRows([]string{"expiry_date"}).AddRow(start.AddDate(0, 0, 26)))
			}
			c := &strategyContext{ctx: t.Context(), engine: e, running: true}
			source := `options.get_expiries("NIFTY", "2026-01-01", "2026-06-30"` + tt.argument + `)`
			value, err := starlark.Eval(newStrategyThread("test", c), "expiries.star", source, scriptBuiltins())
			if tt.invalid {
				if err == nil || !strings.Contains(err.Error(), "expiry_type") {
					t.Fatalf("expected an expiry_type error, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			values := value.(*starlark.List)
			if values.Len() != 1 || !strings.Contains(values.String(), "2026-01-27") {
				t.Fatalf("values=%s", values)
			}
		})
	}
}
