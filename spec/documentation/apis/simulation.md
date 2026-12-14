# Simulation

A simulation recreates the passage of time over a historical date range so a
strategy can respond to market conditions as they change.

In live markets, updates can arrive milliseconds apart. Lab advances the
simulation clock one minute at a time. Each of these steps during a trading
session is a **simulation tick**.

At each tick, Lab calls a function you provide. In this callback, you decide
which market data to read, which trading conditions to evaluate, and whether
to open, adjust, or close a position.

## `ctx.simulate()`

Generates simulation ticks for the specified date range and calls the supplied
callback once per tick. Each simulation finishes before the next simulation
starts.

### Syntax

```python
ctx.simulate(start_date, end_date, on_candle)
```

### Parameters

| Parameter | Type | Required | Description |
|---|---|---|---|
| `start_date` | `str` | Yes | First date of the simulation, inclusive, in `YYYY-MM-DD` format. |
| `end_date` | `str` | Yes | Last date of the simulation, inclusive, in `YYYY-MM-DD` format. |
| `on_candle` | `callable` | Yes | Function Lab calls with `ctx` at each simulation tick. Read [Callbacks](callbacks.md) to learn what callbacks are, how they work in Lab, and how to use them in your strategy. |

### Returns

`None`

### Example

```python
def run(ctx):
    ctx.simulate(
        start_date="2026-01-01",
        end_date="2026-01-31",
        on_candle=trade
    )


def trade(ctx):
    # Define trading logic
    pass
```

This example simulates January 2026. Passing `on_candle=trade` tells Lab to
call `trade(ctx)` at each tick. The placeholder callback places no trades.

### Execution flow

```text
run(ctx)
    └── ctx.simulate()
            ├── Trading day 1
            │   ├── 09:15 ──► trade(ctx)
            │   ├── 09:16 ──► trade(ctx)
            │   ├── 09:17 ──► trade(ctx)
            │   ├── ...
            │   └── 15:29 ──► trade(ctx)
            ├── Trading day 2
            │   ├── 09:15 ──► trade(ctx)
            │   ├── 09:16 ──► trade(ctx)
            │   ├── ...
            │   └── 15:29 ──► trade(ctx)
            ├── ...
            └── Simulation complete
```

### Restrictions

- Call `ctx.simulate()` from `run(ctx)` or a helper it calls. You cannot start
  a nested simulation from a callback.
- `start_date` must be earlier than or equal to `end_date`.

## Simulation state

Each call to `ctx.simulate()` creates a new **simulation state**. Lab maintains
this state as the clock advances and your strategy executes trades. The same
state lasts for the entire simulation, even when it spans multiple trading days.

Simulation state is managed internally by Lab and can only be accessed or
modified through the APIs provided by Lab.

### Components of simulation state

| Component | What Lab tracks |
|---|---|
| Simulation ID | Lab assigns each simulation a unique ID in call order, starting at `"1"` for each backtest. |
| Simulation clock | The current simulated date and time. |
| Positions | Open and closed positions for each symbol traded. |
| Trades | Each execution, including its ID, time, price, and quantity. |
| Profit and loss | Realized and unrealized P&L for each position and how they change over time. |
| Indicator state | Information used to calculate technical indicators. |
| Market data cache | Candles stored temporarily for the current trading day. |
| Instrument metadata | Details about instruments the simulation has accessed, such as lot size. |

### Simulation isolation

Each simulation starts with no positions or trades and fresh indicator state.
You can simulate overlapping date ranges in any order. Even when two simulations
use the same dates and callback, neither can access the other's internal state.

### Simulation state vs strategy state

Your strategy can use `ctx.state` to remember information between simulations
in the same backtest. Lab keeps this dictionary separate from simulation state.

| Property | Simulation state | Strategy state |
|---|---|---|
| Managed by | Lab | Your strategy |
| Created at | Start of each simulation | Start of each backtest |
| Scope | One simulation | The entire backtest |
| Access | Selected values and operations through Lab APIs | Direct access through `ctx.state` |
| Persists across simulations | No | Yes, unless your strategy clears it |
| Purpose | Track simulation progress and trading activity | Store data you choose to remember |

See [State management](state.md) for details on storing and clearing strategy data.

## Related topics

- [Lifecycle](../lifecycle.md)
- [Context](context.md)
- [Market data](market_data.md)
- [Results](../results.md)
