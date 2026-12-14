package scripting

import (
	"fmt"
	"math"
	"time"

	"go.starlark.net/starlark"

	"optionsbacktest/options"
)

// filterValue is an immutable selection request; construction performs no queries.
type filterValue struct {
	options.Filter
}

func (f *filterValue) String() string {
	if f.Tolerance != nil {
		return fmt.Sprintf("options.filter(type=%q, value=%g, tolerance=%g)", f.Filter.Type, f.Value, *f.Tolerance)
	}
	return fmt.Sprintf("options.filter(type=%q, value=%g)", f.Filter.Type, f.Value)
}
func (*filterValue) Type() string          { return "filter" }
func (*filterValue) Freeze()               {}
func (*filterValue) Truth() starlark.Bool  { return starlark.True }
func (*filterValue) Hash() (uint32, error) { return 0, fmt.Errorf("filters are unhashable") }

func newFilter(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var filter options.Filter
	var value starlark.Value
	var tolerance starlark.Value
	if err := starlark.UnpackArgs(b.Name(), args, kwargs, "type", &filter.Type, "value", &value, "tolerance?", &tolerance); err != nil {
		return nil, err
	}
	var ok bool
	filter.Value, ok = starlark.AsFloat(value)
	if !ok {
		return nil, fmt.Errorf("filter value must be a number, got %s", value.Type())
	}
	switch filter.Type {
	case "delta", "offset", "price":
	default:
		return nil, fmt.Errorf("invalid filter type %q: expected delta, offset, or price", filter.Type)
	}
	if tolerance != nil {
		if filter.Type != "delta" {
			return nil, fmt.Errorf("tolerance is only supported for delta filters")
		}
		number, ok := starlark.AsFloat(tolerance)
		if !ok || math.IsNaN(number) || math.IsInf(number, 0) || number < 0 {
			return nil, fmt.Errorf("tolerance must be a finite nonnegative number")
		}
		filter.Tolerance = &number
	}
	return &filterValue{Filter: filter}, nil
}

func getTradingSymbol(thread *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var underlying, expiry, optionType string
	var filter starlark.Value
	if err := starlark.UnpackArgs(b.Name(), args, kwargs,
		"underlying", &underlying, "expiry", &expiry, "option_type", &optionType, "filter", &filter); err != nil {
		return nil, err
	}
	if underlying == "" {
		return nil, fmt.Errorf("underlying must be nonempty")
	}
	expiryDate, err := time.Parse(time.DateOnly, expiry)
	if err != nil {
		return nil, fmt.Errorf("expiry: %w", err)
	}
	if optionType != "CE" && optionType != "PE" {
		return nil, fmt.Errorf("invalid option_type %q: expected CE or PE", optionType)
	}
	selection, ok := filter.(*filterValue)
	if !ok {
		return nil, fmt.Errorf("filter must be constructed with options.filter(type=..., value=...)")
	}
	c, ok := getStrategyContext(thread)
	if !ok || c.running || c.execution == nil {
		return nil, fmt.Errorf("options.get_trading_symbol is only available during on_candle")
	}
	symbol, err := c.execution.Options.GetTradingSymbol(underlying, expiryDate, optionType, selection.Filter)
	if err != nil {
		return nil, err
	}
	if symbol == "" {
		return starlark.None, nil
	}
	return starlark.String(symbol), nil
}
