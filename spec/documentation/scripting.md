# Writing a Lab strategy

Lab loads the script, freezes its globals and calls `run(ctx)` once. Start a
simulation there. Pass a function to `on_candle` and Lab calls it once per
simulated minute with the same [context](apis/context.md).

## First strategy

This example buys one NIFTY unit at the 09:30 open and attempts to close it
from 15:15 onward. A missing entry candle skips entry. A missing exit candle
delays the next attempt until the next tick. If no exit succeeds, the position
stays open in the result.

```python
def run(ctx):
    simulate("2026-01-05", "2026-01-05", on_candle=trade)

def trade(ctx):
    if ctx.tick_time != "09:30" and ctx.tick_time < "15:15":
        return
    symbol = "NIFTY"
    candle = chart.get_candle(symbol)
    if candle == None:
        return
    if ctx.tick_time == "09:30":
        place_trade(symbol, 1, candle.open)
        return
    positions = get_positions(symbol)
    if positions and positions[0].quantity != 0:
        place_trade(symbol, -positions[0].quantity, candle.open)
```

`trade` is a name chosen by the strategy. `simulate` waits for all callbacks
to finish. Each subsequent simulation starts with an empty position ledger.
Use `ctx.state.clear()` between runs if they should also have independent strategy data.

## When functions are available

| Available | Function | Purpose |
|---|---|---|
| During `run` outside a simulation | [simulate](apis/simulation.md) | Run one inclusive date range. |
| During `run` outside a simulation | [get_expiries](apis/option_chain.md) | List stored expiry dates. |
| Callback only | [chart.get_candle](apis/chart.md) | Read the current minute's OHLC. |
| Callback only | [chart.ema](apis/chart.md) | Read an EMA of completed bars. |
| Callback only | [get_expiry](apis/option_chain.md) | Find an expiry relative to the tick date. |
| Callback only | [option_chain](apis/option_chain.md) | Select a trading symbol. |
| Callback only | [get_lot_size](apis/trading.md) | Find units per lot. |
| Callback only | [place_trade](apis/trading.md) | Execute signed units at a supplied price. |
| Callback only | [get_positions](apis/trading.md) | Inspect a symbol's position. |
| Anywhere | [filter](apis/option_chain.md) | Construct a reusable option selection rule. |
| Anywhere | [date.add](apis/date.md) | Shift a calendar date. |

Expiry objects also provide `expiry.get_dte(date)`. Helper functions have the
same permissions as their caller. Calling a function in the wrong phase raises
an error.

## Running the strategy

1. Check the stored dates and symbols with the MCP tool `get_available_instruments`.
2. Submit the source with `submit_backtest` and keep the returned ID.
3. Poll `get_backtest_status` with that ID. If it fails, inspect the error.
4. Once complete, use `query_backtest_results` to inspect the [results](results.md).

See [Starlark](starlark.md) for language rules and [examples](examples.md) for
multi-leg strategies. [All topics](overview.md).
