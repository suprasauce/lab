package scripting

import (
	"fmt"

	"go.starlark.net/starlark"
)

func getLotSize(thread *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	c, ok := getStrategyContext(thread)
	if !ok || c.running || c.execution == nil {
		return nil, fmt.Errorf("%s is only available during on_candle", b.Name())
	}
	var symbol string
	if err := starlark.UnpackArgs(b.Name(), args, kwargs, "tradingsymbol", &symbol); err != nil {
		return nil, err
	}
	asset, err := c.execution.MarketData.GetInstrument(symbol)
	if err != nil {
		return nil, err
	}
	size := asset.LotSize()
	if size <= 0 {
		return nil, fmt.Errorf("invalid lot size %d for %q", size, symbol)
	}
	return starlark.MakeInt64(size), nil
}
