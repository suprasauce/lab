# Strategy context

Lab passes the same `ctx` object to `run(ctx)` and every callback in one
backtest. It has three attributes. Call [Lab functions](../scripting.md)
directly or through their documented namespaces.

| Attribute | During `run` outside a simulation | During a callback |
|---|---|---|
| `ctx.tick_date` | `None` | Date string such as `"2026-01-05"` |
| `ctx.tick_time` | `None` | Time string such as `"09:30"` in Asia/Kolkata |
| `ctx.state` | Mutable dictionary | The same dictionary |

The clock attributes are read-only. Compare [dates and times](date.md) using
zero-padded strings.

## Remembering and clearing state

`ctx.state` starts empty for each backtest. Its entries persist across ticks,
trading days and calls to `simulate`. Use `get` to supply a default for a missing
key, `update` to store several values and `pop` to remove a key.

```python
def run(ctx):
    for day in ["2026-01-05", "2026-01-06"]:
        ctx.state.clear()
        simulate(day, day, on_candle=remember)

def remember(ctx):
    if "first_open" in ctx.state:
        return
    candle = chart.get_candle("NIFTY")
    if candle != None:
        ctx.state.update({"first_open": candle.open, "time": ctx.tick_time})
```

The example records the first available open separately for each day.
For one continuous simulation, compare `ctx.state.get("day")` with
`ctx.tick_date` and reset only the keys that should change each morning.

`ctx.state.clear()` empties the existing dictionary in place and returns `None`.
Any other reference to it sees the change. Clearing state leaves positions,
trades and indicators intact. Starting another [simulation](simulation.md)
creates fresh positions even if the dictionary still contains old symbols.

[All topics](../overview.md)
