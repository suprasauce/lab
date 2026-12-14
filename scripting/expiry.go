package scripting

import (
	"fmt"
	"strings"
	"time"

	"go.starlark.net/starlark"
)

// expiryValue is an immutable calendar expiry returned by expiry discovery.
type expiryValue struct {
	date       time.Time
	underlying string
}

func getExpiries(thread *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	c, ok := getStrategyContext(thread)
	if !ok || !c.running {
		return nil, fmt.Errorf("options.get_expiries is only available during run outside a simulation")
	}
	var underlying, start, end, expiryType string
	if err := starlark.UnpackArgs(b.Name(), args, kwargs, "underlying", &underlying, "start", &start, "end", &end, "expiry_type?", &expiryType); err != nil {
		return nil, err
	}
	expiryType = strings.ToUpper(expiryType)
	if expiryType != "" && expiryType != "MONTHLY" && expiryType != "WEEKLY" {
		return nil, fmt.Errorf("expiry_type %q is not supported: expected MONTHLY or WEEKLY", expiryType)
	}
	if underlying == "" {
		return nil, fmt.Errorf("underlying must be nonempty")
	}
	startDate, err := time.Parse(time.DateOnly, start)
	if err != nil {
		return nil, fmt.Errorf("start: %w", err)
	}
	endDate, err := time.Parse(time.DateOnly, end)
	if err != nil {
		return nil, fmt.Errorf("end: %w", err)
	}
	if startDate.After(endDate) {
		return nil, fmt.Errorf("start_date must not be after end date")
	}
	dates, err := c.engine.GetExpiries(c.ctx, underlying, startDate, endDate, expiryType)
	if err != nil {
		return nil, fmt.Errorf("get expiries: %w", err)
	}
	values := make([]starlark.Value, len(dates))
	for i, date := range dates {
		values[i] = &expiryValue{date: date, underlying: underlying}
	}
	return starlark.NewList(values), nil
}

func getExpiry(thread *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var underlying, expiryType string
	var offset int
	if err := starlark.UnpackArgs(b.Name(), args, kwargs, "underlying", &underlying, "expiry_type", &expiryType, "offset", &offset); err != nil {
		return nil, err
	}
	if strings.TrimSpace(underlying) == "" {
		return nil, fmt.Errorf("underlying must be nonempty")
	}
	expiryType = strings.ToUpper(expiryType)
	if expiryType != "MONTHLY" && expiryType != "WEEKLY" {
		return nil, fmt.Errorf("expiry_type %q is not supported: expected MONTHLY or WEEKLY", expiryType)
	}
	c, ok := getStrategyContext(thread)
	if !ok || c.running || c.execution == nil {
		return nil, fmt.Errorf("options.get_expiry is only available during on_candle")
	}
	expiry, err := c.execution.Options.GetExpiry(underlying, expiryType, offset)
	if err != nil {
		return nil, err
	}
	if expiry == nil {
		return starlark.None, nil
	}
	return &expiryValue{date: *expiry, underlying: underlying}, nil
}

func (e *expiryValue) String() string {
	return fmt.Sprintf("expiry(%s, %s)", e.underlying, e.date.Format(time.DateOnly))
}
func (*expiryValue) Type() string          { return "expiry" }
func (*expiryValue) Freeze()               {}
func (*expiryValue) Truth() starlark.Bool  { return starlark.True }
func (*expiryValue) Hash() (uint32, error) { return 0, fmt.Errorf("expiry is unhashable") }
func (*expiryValue) AttrNames() []string   { return []string{"date", "underlying", "get_dte"} }
func (e *expiryValue) Attr(name string) (starlark.Value, error) {
	switch name {
	case "date":
		return starlark.String(e.date.Format(time.DateOnly)), nil
	case "underlying":
		return starlark.String(e.underlying), nil
	case "get_dte":
		return starlark.NewBuiltin(name, e.getDTE), nil
	}
	return nil, nil
}

func (e *expiryValue) getDTE(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var dateText string
	if err := starlark.UnpackArgs(b.Name(), args, kwargs, "date", &dateText); err != nil {
		return nil, err
	}
	date, err := time.Parse(time.DateOnly, dateText)
	if err != nil {
		return nil, fmt.Errorf("get_dte date: %w", err)
	}
	// Parse both calendar dates in UTC so clock components and DST cannot affect DTE.
	expiry, err := time.Parse(time.DateOnly, e.date.Format(time.DateOnly))
	if err != nil {
		return nil, err
	}
	return starlark.MakeInt(int(expiry.Sub(date) / (24 * time.Hour))), nil
}
