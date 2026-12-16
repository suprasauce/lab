package scripting

import (
	"fmt"

	"go.starlark.net/starlark"
	"go.starlark.net/starlarkstruct"
)

func getInstrument(thread *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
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
	value := starlarkstruct.FromStringDict(starlark.String("instrument"), starlark.StringDict{
		"trading_symbol": starlark.String(asset.TradingSymbol),
		"lot_size":       starlark.MakeInt64(asset.LotSize()),
		"is_option":      starlark.Bool(asset.IsOption()),
	})
	value.Freeze()
	return value, nil
}
