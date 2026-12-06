# Simulation lifecycle, callbacks, and state

Topic: `lifecycle`. All Lab calls accept positional or keyword arguments. Unless a
default is explicitly shown, every parameter is required. Wrong types, missing,
duplicate, or unknown arguments raise a Starlark error. Errors abort the backtest;
Starlark scripts have no try/except. API examples marked "callback fragment" belong
inside a function passed to simulate.

## Entry point: run(ctx)

Define a callable `run(ctx)` at module scope. Lab executes module-level expressions,
checks for run, freezes globals, then calls run once with a strategy context.
A wrong run signature fails when called. Its return value is ignored. A run that
performs no simulations is valid and produces empty results.

## ctx.simulate(start_date, end_date, on_candle) -> None

Runs a date range synchronously, then returns to the next statement in run.
Only allowed during run, outside a simulation (including helpers called by run).

| Parameter | Type | Meaning |
|---|---|---|
| start_date | str | Inclusive first date, YYYY-MM-DD. |
| end_date | str | Inclusive last date, YYYY-MM-DD; must be >= start_date. |
| on_candle | callable | Function accepting ctx. Pass the function, not its name string or the result of calling it. |

No defaults. Errors: invalid dates or reversed range, non-callable callback,
nested simulation, callback arity/runtime failures, or repository failures.
Each call creates fresh positions, trade sequence, and EMA metadata; simulation
IDs are "1", "2", etc. in call order, restarting per backtest. Ranges can overlap
or be requested out of date order; they remain independent executions.

```python
def run(ctx):
    ctx.state.clear()
    ctx.simulate(start_date="2026-01-01", end_date="2026-01-01", on_candle=trade)


def trade(ctx):
    pass
```

Different simulations may pass different callbacks. Callback names are arbitrary.
Callback return values are ignored; returning ends only that minute's evaluation.

## Session detection and callback order

The calendar uses stored one-minute underlying candles for **underlying ID 1**
(NIFTY in the current database), regardless of instruments the strategy trades.
A day is processed if at least one such candle starts in [09:15, 15:30) IST.
Otherwise the entire day is skipped. There is no separate exchange calendar.

On a processed day, all minutes 09:15 through 15:29 receive one callback, even if
that particular minute has no market data. For each minute T:

1. Set execution time to T.
2. Clear each position's old candle. Load the current candle for open positions.
3. Mark open positions using their retained previous candle's Close **only if**
   that candle ends exactly at T. Update the current unrealized P&L value.
4. Append a P&L snapshot to each open position, retaining its mark during gaps.
   Append one final snapshot for positions closed since their last recorded point;
   skip already-recorded closed positions.
5. Call the supplied function with ctx. Trades execute immediately, in script order.

At 15:30, steps 1-4 run once more without a callback. A current 15:30 candle might
be loaded internally, but no strategy can trade from a 15:30 callback. There are
no callbacks outside session hours. A data gap does not pause the clock.

Each position's history begins at the advance after its first trade. A trade during
step 5 affects the next advance's snapshot; it does not add a history point itself.
After a full close, append one final point, then stop until reopening. No history
is recorded before a position exists; there is no simulation-level history.
See [results](results.md) for the compact pnl_history array format. This history
is not exposed to the strategy through position snapshots.

## Context attributes and state

| Attribute | Type | Semantics |
|---|---|---|
| ctx.date | str or None | YYYY-MM-DD during a callback; None outside simulations. |
| ctx.time | str or None | Zero-padded 24-hour HH:mm in Asia/Kolkata during a callback; None outside simulations. |
| ctx.state | dict | Starts empty per backtest; mutable and shared across callbacks and simulations. |

Compare `ctx.time >= "15:15"` or ISO dates as strings. Neither is a datetime object.
State can hold nested Starlark values; it is not automatically cleared on a new day,
expiry, or simulate call. `ctx.state.clear()` clears the same object and preserves
aliases. Clear explicitly before independent simulations. Open positions do not
carry between simulations, even if state still remembers their symbols.

### ctx.clear_state() -> None

No parameters or defaults. Clears ctx.state in place; usable in run or callbacks.
Errors: supplied arguments, or Starlark refusing mutation (e.g. clearing a dict
while iterating it). It does not close positions, clear trades, or reset indicators.

```python
# Inside run or a callback.
ctx.state["entered"] = False
ctx.clear_state()
```

### date.add(date, days) -> str

Global helper, usable during loading, run, or callbacks. Required `date: str`
(YYYY-MM-DD) and `days: int` (positive, zero, or negative); no defaults. Returns the
shifted ISO calendar date. Errors: invalid date, wrong types or argument count.

```python
start = date.add(date="2026-01-29", days=-45)
```

Positions are not liquidated automatically at day, expiry, or simulation end.
For independent intraday runs, simulate each day separately and clear script state.
For overnight exposure, use a continuous range. See [market data](market_data.md)
for candle visibility and [trading](trading.md) for accounting.
