package scripting

import (
	"strings"
	"testing"
	"time"

	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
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
			calls := 0
			c := &strategyContext{initializing: true, configured: true, getExpiries: func(symbol string, start, end time.Time, kind string) ([]time.Time, error) {
				calls++
				if symbol != "NIFTY" || start.Format(time.DateOnly) != "2026-01-01" || end.Format(time.DateOnly) != "2026-06-30" || kind != tt.want {
					t.Fatalf("unexpected query input: %s %s %s %s", symbol, start, end, kind)
				}
				return []time.Time{time.Date(2026, 1, 27, 0, 0, 0, 0, time.UTC)}, nil
			}}
			source := `expiries = ctx.get_expiries("NIFTY", "2026-01-01", "2026-06-30"` + tt.argument + `)`
			globals, err := starlark.ExecFileOptions(&syntax.FileOptions{}, &starlark.Thread{}, "expiries.star", source, starlark.StringDict{"ctx": c})
			if tt.invalid {
				if err == nil || calls != 0 {
					t.Fatalf("error=%v calls=%d", err, calls)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			values := globals["expiries"].(*starlark.List)
			if calls != 1 || values.Len() != 1 || !strings.Contains(values.String(), "2026-01-27") {
				t.Fatalf("calls=%d values=%s", calls, values)
			}
		})
	}
}
