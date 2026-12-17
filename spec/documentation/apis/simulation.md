# Simulations and callbacks

## simulate(start_date, end_date, on_candle)

Call `simulate` in `run(ctx)` or one of its helpers. It runs synchronously and
returns `None`. You can run multiple simulations in any order, including
overlapping dates. Nesting a simulation inside a callback raises an error.

| Required argument | Type | Meaning |
|---|---|---|
| `start_date` | str | Inclusive first calendar date in `YYYY-MM-DD` format. |
| `end_date` | str | Inclusive last date, on or after the first date. |
| `on_candle` | callable | Function accepting one argument, `ctx`. |

```python
def run(ctx):
    simulate(start_date="2026-01-05", end_date="2026-01-09", on_candle=observe)

def observe(ctx):
    if ctx.tick_time == "09:15":
        ctx.state["sessions"] = ctx.state.get("sessions", 0) + 1
```

Pass the function itself as `on_candle=observe`. Lab ignores its return value.
A `return` inside the callback ends that tick's work. Invalid dates, a reversed
range, a non-callable argument or an error during execution abort the backtest.

## Trading session and tick order

Lab uses the stored one-minute candles for underlying ID 1 (NIFTY in the
current database) to detect sessions, regardless of which symbol you trade.
It processes a date if at least one of those candles starts at or after 09:15
and before 15:30 IST. It skips other dates.

On each qualifying day Lab makes **375 callbacks**, one per minute from 09:15
through 15:29 inclusive. Even a missing candle gets a callback. At time T, Lab
performs these steps in order.

1. Set the [clock](context.md) to T and fetch the current candle for each open position.
2. Mark unrealized P&L using the previous candle's close only if that candle
   ends exactly at T. A gap preserves the previous mark.
3. Record a [history point](../results.md) if realized or unrealized P&L changed.
4. Invoke the callback. Orders execute immediately in script order. All changes
   made during the callback are sampled together at the next advance.

At 15:30 Lab performs steps 1–3 once more. There is no 15:30 callback.
The engine never forces liquidation at a day, expiry or simulation boundary.
Read [chart](chart.md) before using the current candle's high, low or close.

## What survives a simulation

Each call starts with fresh positions, trade numbering, indicator state and
market data caches. The service resolves each instrument once and loads
one-minute candles on demand in seven-calendar-day windows. A window includes
missing minutes. Scripts can request only the current minute through
`chart.get_candle`.

Lab assigns simulation IDs `"1"`, `"2"` and so on in call order, including
simulations without trades. A completed simulation retains its ID and position
ledger. Runtime candles and caches are excluded from saved results.

Use one continuous date range to carry positions across sessions. Separate
calls to `simulate` share only the strategy's `ctx.state` dictionary as mutable
script state. Clear it between independent runs when appropriate.

[Date arithmetic](date.md) · [Trading](trading.md) · [All topics](../overview.md)
