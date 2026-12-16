# Context

The strategy context (`ctx`) holds strategy state and the current simulation time.

Lab creates a new context at the start of each backtest and passes it to
`run(ctx)`. Every callback in every simulation within that backtest receives
the same context.

## Attributes

| Attribute | Description | `run(ctx)` | Callback |
|---|---|:---:|:---:|
| `ctx.tick_date` | [Current simulation date](date_time.md). | `None` | ✓ |
| `ctx.tick_time` | [Current simulation time](date_time.md). | `None` | ✓ |
| `ctx.state` | [Strategy-defined data](state.md). | ✓ | ✓ |

## Related functions

| Function | `run(ctx)` | Callback | Reference |
|---|:---:|:---:|---|
| `simulate()` | ✓ | ✗ | [Simulation](simulation.md) |
| `ctx.state.clear()` | ✓ | ✓ | [State management](state.md) |
| `chart.get_candle()` | ✗ | ✓ | [Market data](market_data.md) |
| `place_trade()` | ✗ | ✓ | [Trading](trading.md) |
| `get_positions()` | ✗ | ✓ | [Trading](trading.md) |
| `instrument.get()` | ✗ | ✓ | [Instrument metadata](trading.md) |
| `options.get_expiries()` | ✓ | ✗ | [Option chain](option_chain.md) |
| `options.get_expiry()` | ✗ | ✓ | [Option chain](option_chain.md) |
| `options.get_trading_symbol()` | ✗ | ✓ | [Option chain](option_chain.md) |

Calling a function where it is unavailable raises an error and stops the backtest.
