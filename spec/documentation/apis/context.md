# Context

The strategy context (`ctx`) is an object Lab provides so your strategy can
interact with the backtesting engine through its attributes and methods.

Lab creates a new context at the start of each backtest and passes it to
`run(ctx)`. Every callback in every simulation within that backtest receives
the same context.

Available attributes and methods depend on whether you're in `run(ctx)` or
a callback. Helper functions follow the same rules as their caller.

## Attributes

| Attribute | Description | `run(ctx)` | Callback |
|---|---|:---:|:---:|
| `ctx.date` | [Current simulation date](date_time.md). | `None` | ✓ |
| `ctx.time` | [Current simulation time](date_time.md). | `None` | ✓ |
| `ctx.state` | [Strategy-defined data](state.md). | ✓ | ✓ |

## Methods

| Method | `run(ctx)` | Callback | Reference |
|---|:---:|:---:|---|
| `ctx.simulate()` | ✓ | ✗ | [Simulation](simulation.md) |
| `ctx.clear_state()` | ✓ | ✓ | [State management](state.md) |
| `ctx.get_candle()` | ✗ | ✓ | [Market data](market_data.md) |
| `ctx.place_trade()` | ✗ | ✓ | [Trading](trading.md) |
| `ctx.get_positions()` | ✗ | ✓ | [Trading](trading.md) |
| `ctx.get_lot_size()` | ✗ | ✓ | [Instruments](instruments.md) |
| `ctx.get_expiries()` | ✓ | ✗ | [Option chain](option_chain.md) |
| `ctx.get_expiry()` | ✗ | ✓ | [Option chain](option_chain.md) |
| `ctx.option_chain()` | ✗ | ✓ | [Option chain](option_chain.md) |

Calling a method where it is unavailable raises an error and stops the backtest.
