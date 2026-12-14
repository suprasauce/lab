# Callbacks

A callback is a function you define for Lab to call during a simulation.
Lab calls it once per simulation tick. Your callback decides what to do at
that moment, such as checking a price, placing a trade, or waiting for the
next tick.

## Defining a callback

```python
def trade(ctx):
    # Define trading logic
    pass
```

You can choose any function name. Lab passes one argument, the same
[strategy context](context.md) that `run(ctx)` receives.

## Registering a callback

Pass the function itself to the `on_candle` parameter of
[`ctx.simulate()`](simulation.md). Each simulation can use a different callback.

Use `on_candle=trade`. Writing `trade(ctx)` here would call the function
immediately, before the simulation starts.

## Execution and return values

Lab calls the callback once per tick throughout the simulation period.

Lab ignores the callback's return value. Use `return` to skip the rest of
the current tick. Lab calls the function again at the next tick. If the
callback raises an error, the backtest stops.

## Example

This callback saves the opening price of NIFTY's 09:30 candle in
[`ctx.state`](state.md) if the candle is available.

```python
def run(ctx):
    ctx.simulate("2026-01-05", "2026-01-05", on_candle=record_price)


def record_price(ctx):
    if ctx.time != "09:30":
        return

    candle = ctx.get_candle("NIFTY")
    if candle != None:
        ctx.state["price_at_0930"] = candle.open
```

Lab calls `record_price(ctx)` every minute of the session. The time check
limits the candle lookup to the 09:30 tick.
