# Lab Starlark API

Reference for generating strategies against the current Go implementation. Starlark
is Python-like, but it is not Python: do not import Python libraries or invent APIs.

## The script controls the candle

Each `on_candle(ctx)` callback represents one simulation minute. The callback
receives a context, not a candle argument: use `ctx.get_candle(symbol)` to access
that instrument's candle, or `position.candle` for an open position.

At `ctx.time == "09:19"`, the full **09:19–09:20** candle is available, including
Open, High, Low, and Close. The script decides how to use those values:

- Choose prices for signals, entries, exits, stops, and adjustments.
- Use any OHLC value or a numeric expression as a trade's execution price.
- Decide whether and in what order to evaluate intrabar prices. There is no
  engine-defined High/Low path or automatic stop-loss processing.
- Execute several trades within the same callback; later statements can observe
  the updated position. Entry and exit can happen within the same candle.

`ctx.place_trade(symbol, quantity, price)` executes immediately at the price the
script supplies. The script author owns chronological consistency, including
whether a decision using Close can justify a chosen execution price.

The engine advances the minute clock, retrieves data, resolves instruments,
applies position accounting, and records results. It does not choose the strategy's
rules or execution prices. Missing instrument candles return `None`; the clock
still advances and the script decides what to do.

## Lifecycle and time

- Define `initialize(ctx)` and `on_candle(ctx)`.
- `initialize` runs once. Call `ctx.configure()` before discovering expiry ranges
  or starting simulations. It takes no arguments and can be called only once.
- `ctx.simulate(start_date, end_date)` runs synchronously over inclusive calendar
  dates. It is available only during initialization.
- The engine advances one minute at a time on sessions with NIFTY candle data.
  `on_candle` runs from **09:15 through 15:29 IST**. At 15:30, positions receive
  their final completed-candle P&L update without a script callback.
- Every simulation has fresh positions, trades, and indicator state. Positions
  are not automatically closed at session or simulation end.
- `ctx.state` is a mutable dictionary. It persists across callbacks and simulations
  within a backtest. Use `ctx.state.clear()` or `ctx.clear_state()` explicitly.
  For fresh daily positions, call `simulate(day, day)` separately for each day.
- Top-level script globals are frozen after loading; keep mutable runtime state
  in `ctx.state`.

During callbacks, `ctx.date` is `"YYYY-MM-DD"` and `ctx.time` is `"HH:mm"` in
Asia/Kolkata. Compare time using padded strings, e.g. `ctx.time >= "09:30"`.
Use `date.add(date, days)` to shift an ISO date by calendar days, including holidays.

## Context functions

All arguments shown are required. Positional and keyword arguments are supported.
Except where initialization is specified, functions require an active `on_candle`.

| Function | Return / behavior |
|---|---|
| `ctx.configure()` | Initialization only; returns `None`. |
| `ctx.simulate(start_date, end_date)` | Initialization only; ISO date strings; returns `None` after execution. |
| `ctx.get_expiries(underlying, start, end)` | Initialization after configuration; ascending list of stored expiry objects within the inclusive ISO date range, or `[]`. |
| `ctx.get_expiry(underlying, expiry_type, offset)` | Expiry object or `None`. Type is `"MONTHLY"` or `"WEEKLY"` (case-insensitive). Offset `0` is the nearest stored expiry on/after `ctx.date`, `1` the following expiry, `-1` the one before the base. Weekly selection includes monthly expiry weeks. |
| `ctx.get_candle(tradingsymbol)` | Current minute's full 1-minute candle, or `None` if missing. Unknown instruments raise an error. |
| `ctx.get_lot_size(tradingsymbol)` | Integer units per lot from an option's expiry; `1` for an underlying. Unknown instruments raise an error. No open position is required. |
| `ctx.option_chain(underlying, expiry, option_type, filter)` | Selected trading symbol string or `None` when no matching current data/contract is available. `expiry` is an ISO date string; `option_type` is `"CE"` or `"PE"`. Unavailable option-chain ingestion or database failures raise errors. |
| `ctx.place_trade(tradingsymbol, quantity, price)` | Executes immediately and returns a trade ID string, e.g. `"1/1"`. See execution rules below. |
| `ctx.get_positions(tradingsymbol)` | List containing the symbol's position, open or closed, or `[]` if it has never been traded in this simulation. |
| `ctx.clear_state()` | Clears the same state dictionary; returns `None`. Also usable during initialization. |

Expiry objects expose `.date` (ISO string), `.underlying` (symbol), and
`.get_dte(date)` (integer calendar days from the supplied ISO date to expiry).

## Option selection and indicators

Construct selection requests with the global `filter(type, value)` function:

| Filter type | Value and behavior |
|---|---|
| `"offset"` | Whole-number offset from `-40` to `40`. ATM is the current underlying Open rounded to the nearest ₹50, with midpoint rounded upward. Positive offsets increase strike; negative offsets decrease it, for both CE and PE. |
| `"delta"` | Target absolute delta from `0.10` to `1`, inclusive. Selects the closest valid magnitude using current-minute underlying and option Opens and time to expiry at `ctx.time`. |
| `"price"` | Accepted by the constructor, but selection is not implemented and raises an error. |

For offset and delta, missing current-minute underlying data does not fall back to
another minute or the previous session. The engine reads PostgreSQL only; scripts
do not trigger external ingestion.

`chart.ema(tradingsymbol, period, timeframe)` returns a numeric EMA in rupees, or
`None` if no complete aggregated candle is available. Period must be a positive
integer; only `"5m"` is exposed. It aggregates stored 1-minute candles into complete
5-minute candles aligned to 09:15, seeds from the first complete Close, and updates
incrementally. At 09:20, the 09:15–09:20 candle can contribute. Incomplete windows
are skipped; a missing latest window can leave the previous EMA available.

## Candle and position values

Candle attributes: `timestamp` (RFC3339 IST start-time string), `open`, `high`,
`low`, and `close` (numbers in rupees).

Position attributes:

| Attribute | Meaning |
|---|---|
| `simulation_id` | String identifying the simulation within this backtest. |
| `status` | `"OPEN"` when quantity is nonzero; otherwise `"CLOSED"`. |
| `quantity` | Signed integer lots for options or units for underlyings. |
| `average_price` | Weighted average price of open exposure, in rupees. |
| `realized_pnl` | Accumulated realized P&L in rupees across closes and reopenings. |
| `candle` | Current minute's full candle; `None` if missing or position closed. |

Values are read-only snapshots. Fetch positions again after a trade to observe
changes. To calculate unrealized P&L at a script-selected price:

`(price - position.average_price) * position.quantity * ctx.get_lot_size(symbol)`

## Execution rules

- `place_trade` takes a nonempty trading symbol, nonzero signed integer quantity,
  and finite nonnegative numeric price in rupees. Prices are rounded to integer
  paise internally. Positive quantity buys; negative quantity sells.
- The supplied price is used immediately, even if outside the candle range.
  Missing candle data does not prohibit an explicit-price trade. Successful calls
  return the actual recorded trade ID; position changes are visible immediately.
- There is one position per symbol per simulation. Adding in the same direction
  updates its weighted average, rounded to the nearest paise. Partial exits realize
  P&L only on closed quantity and preserve the remaining average. Crossing through
  zero realizes the old exposure, then holds the excess in the same position at
  the trade's price. One call records one trade with the full signed quantity.
- Trades use the current minute timestamp. Multiple trades in that minute have
  distinct IDs but the same timestamp. No order queue, order lookup, or fill policy
  exists.
- Missing data commonly returns `None` or an empty list as documented above;
  malformed arguments, unknown symbols, and repository errors fail the backtest.

### Internal P&L history

Separate from script decisions, the engine marks unrealized P&L when a candle
finishes. At 09:18 it uses the 09:17 Close while exposing the 09:18 candle to the
script. New exposure starts unmarked; missing completed candles preserve the last
mark and skip the periodic history point. Realized P&L changes immediately when
the script closes exposure. Internal marks do not determine execution prices.

## Minimal example: Open entry and Close exit

This example buys one NIFTY unit at Open and sells it at Close within the first
available candle from 09:30. Both trades execute during the same callback. The
script explicitly chooses Open before Close; the engine imposes no price path.

```python
def initialize(ctx):
    ctx.configure()
    ctx.state.clear()
    ctx.simulate(start_date="2026-01-05", end_date="2026-01-05")


def on_candle(ctx):
    if ctx.time < "09:30" or "entry_trade_id" in ctx.state:
        return

    candle = ctx.get_candle("NIFTY")
    if candle == None:
        return

    ctx.state["entry_trade_id"] = ctx.place_trade(
        tradingsymbol="NIFTY", quantity=1, price=candle.open,
    )
    ctx.state["exit_trade_id"] = ctx.place_trade(
        tradingsymbol="NIFTY", quantity=-1, price=candle.close,
    )
```
