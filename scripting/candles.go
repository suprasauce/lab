package scripting

import (
	"fmt"
	"time"

	"go.starlark.net/starlark"

	"optionsbacktest/models"
)

const tickDateTimeLayout = "2006-01-02 15:04"

func getCandles(thread *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	c, ok := getStrategyContext(thread)
	if !ok || c.running || c.execution == nil {
		return nil, fmt.Errorf("%s is only available during on_candle", b.Name())
	}
	var symbol, start, end, interval string
	if err := starlark.UnpackArgs(b.Name(), args, kwargs,
		"symbol", &symbol, "from_time", &start, "to_time", &end, "interval", &interval); err != nil {
		return nil, err
	}
	location := c.execution.Time.Location()
	from, err := time.ParseInLocation(tickDateTimeLayout, start, location)
	if err != nil {
		return nil, fmt.Errorf("%s: from_time must be YYYY-MM-DD HH:MM in IST: %w", b.Name(), err)
	}
	to, err := time.ParseInLocation(tickDateTimeLayout, end, location)
	if err != nil {
		return nil, fmt.Errorf("%s: to_time must be YYYY-MM-DD HH:MM in IST: %w", b.Name(), err)
	}
	history, err := c.execution.GetCandles(symbol, from, to, models.Interval(interval))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", b.Name(), err)
	}
	// Candle fields are read-only and converted to Starlark on demand.
	values := make([]starlark.Value, len(history))
	for i := range values {
		values[i] = (*candleValue)(&history[i])
	}
	return starlark.NewList(values), nil
}

type candleValue models.Candle

func (c *candleValue) String() string      { return "candle(" + c.Timestamp.Format(time.RFC3339) + ")" }
func (*candleValue) Type() string          { return "candle" }
func (*candleValue) Freeze()               {}
func (*candleValue) Truth() starlark.Bool  { return starlark.True }
func (*candleValue) Hash() (uint32, error) { return 0, fmt.Errorf("candle is unhashable") }
func (*candleValue) AttrNames() []string {
	return []string{"timestamp", "date", "time_open", "open", "high", "low", "close", "volume"}
}

func (c *candleValue) Attr(name string) (starlark.Value, error) {
	switch name {
	case "timestamp":
		return starlark.String(c.Timestamp.Format(time.RFC3339)), nil
	case "date":
		return starlark.String(c.Timestamp.Format(time.DateOnly)), nil
	case "time_open":
		return starlark.String(c.Timestamp.Format("15:04")), nil
	case "volume":
		return starlark.MakeInt64(c.Volume), nil
	case "open":
		return starlark.Float(float64(c.Open) / 100), nil
	case "high":
		return starlark.Float(float64(c.High) / 100), nil
	case "low":
		return starlark.Float(float64(c.Low) / 100), nil
	case "close":
		return starlark.Float(float64(c.Close) / 100), nil
	}
	return nil, nil
}
