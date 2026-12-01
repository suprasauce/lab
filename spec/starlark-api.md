# Lab Starlark API

Authoritative reference for the current Go engine. Generate code from these rules,
not from conventions used by brokers or other backtesting libraries. Starlark is
Python-like, not Python: use its built-ins and the APIs below, without imports.

## Essential rules

| Topic | Exact Lab behavior |
|---|---|
| Option quantity | Signed **lots**, everywhere exposed to the script: `-1` sells one lot, `+1` buys one lot. |
| Underlying quantity | Signed units: `+1` buys one NIFTY unit. |
| Lot size | The engine multiplies option P&L by units per lot internally. Do not multiply a trade quantity by `get_lot_size()`. |
| Price | Numbers in rupees, not integer paise. |
| Execution | `place_trade()` executes immediately at the supplied price and current simulation minute. |
| Candle | The current minute's full Open, High, Low, and Close are available. The script chooses how to use them. |
| Simulation | Each `simulate()` has fresh positions, trades, and indicator state. |
| Script state | `ctx.state` persists between simulations until explicitly cleared. |
| Position exit | The script must close positions; the engine does not close them automatically. |

A request saying "sell one option lot" is fully specified as `quantity=-1`.
Do not ask whether to convert it to underlying units. A request explicitly asking
for each expiry in a date range means iterate those expiries; do not replace it
with one cached nearest expiry. Ask follow-ups for genuinely missing trading
rules or unavailable API capabilities, not to reconfirm rules already supplied.

## The script controls the candle

Each `on_candle(ctx)` callback represents one simulation minute. It receives a
context, not a candle argument. Fetch an instrument with `ctx.get_candle(symbol)`
or inspect an open position's `position.candle`.

At `ctx.time == "09:19"`, the full **09:19-09:20** one-minute candle is available.
The script may use its Open, High, Low, Close, or a numeric expression for signals
and execution. The engine does not impose a High/Low path, process stops, or
choose trade prices. If intrabar ordering matters, specify it in the strategy.

`place_trade()` is synchronous. Multiple trades can happen in the same callback,
including entry at Open and exit at Close. All receive the same minute timestamp.
The script author owns chronological consistency: a decision using Close does
not automatically justify a fill at that candle's earlier Open.

A missing current candle returns `None`; the clock continues. Choose whether to
skip, retry, or use an explicitly specified numeric execution price. A missing
candle is different from an unknown instrument or database error, which raises
an error. Do not silently substitute another candle or invent a price.

## Lifecycle, time, and state

Define both `initialize(ctx)` and `on_candle(ctx)`.

1. `initialize` runs once. Call `ctx.configure()` once, with no arguments.
2. Discover any required expiry ranges during initialization.
3. Call `ctx.simulate(start_date=..., end_date=...)` during initialization. It runs
   synchronously, invokes `on_candle` repeatedly, then returns to the next line
   in `initialize`. Dates are inclusive.
4. Each simulation starts with fresh positions, trades, and indicator state.
   It does not clear `ctx.state`. Clear the dictionary explicitly when required.

`ctx.date` is `"YYYY-MM-DD"` and `ctx.time` is padded 24-hour `"HH:mm"`, both in
Asia/Kolkata, during callbacks. Compare times as strings: `ctx.time >= "15:15"`.
They are `None` outside an active callback.

Sessions are determined by stored NIFTY data, not a separate holiday calendar.
Callbacks run every minute from **09:15 through 15:29**. At 15:30 the engine updates
final completed-candle P&L without invoking the script. Do not schedule a callback
condition that first becomes true at 15:30.

Top-level globals are frozen after loading. Keep mutable state in `ctx.state`,
which supports normal Starlark dictionary operations such as `.get()`, `.clear()`,
and `.update()`. A fresh backtest starts with an empty dictionary. For an intraday
strategy with fresh positions each day, call `simulate(day, day)` separately and
clear state before each call. A single six-month simulation can hold positions
overnight; it is not automatically intraday.

## Context API

Arguments are required unless explicitly marked optional. Positional and keyword arguments are supported.
Functions marked callback-only require an active `on_candle`.

| Call | When | Return and behavior |
|---|---|---|
| `ctx.configure()` | Once in `initialize` | `None`; no configuration arguments. |
| `ctx.simulate(start_date, end_date)` | `initialize`, after configure | `None` after an inclusive date-range simulation finishes. Both arguments are ISO date strings. |
| `ctx.get_expiries(underlying, start, end, expiry_type="")` | `initialize`, after configure | Ascending list of stored expiry objects in the inclusive range, or `[]`. Optional type MONTHLY selects only monthly rows; WEEKLY includes weekly and monthly rows. Omission/empty string returns all types. Type is case-insensitive. |
| `ctx.get_expiry(underlying, expiry_type, offset)` | Callback only | Selected expiry object or `None`. Type is MONTHLY or WEEKLY (case-insensitive). |
| `ctx.get_candle(tradingsymbol)` | Callback only | Current one-minute candle or `None` when missing. Unknown symbols raise an error. |
| `ctx.get_lot_size(tradingsymbol)` | Callback only | Units per lot for options; `1` for an underlying. No position is required. |
| `ctx.option_chain(underlying, expiry, option_type, filter)` | Callback only | Trading symbol string or `None`. Expiry is an ISO date string; type is CE or PE. |
| `ctx.place_trade(tradingsymbol, quantity, price)` | Callback only | Immediate execution; returns the recorded trade ID, such as `"1/1"`. Quantity is signed lots for options or units for underlyings. |
| `ctx.get_positions(tradingsymbol)` | Callback only | A list containing the symbol's position, whether open or closed, or `[]` if never traded in this simulation. |
| `ctx.clear_state()` | Initialization or callback | Clears the same dictionary; returns `None`. Equivalent to `ctx.state.clear()`. |

## Sizing and trade execution

**Option trade quantities are lots, not shares or underlying units.** Position
quantities returned by `get_positions()` use the same convention.

```python
# Fragments inside on_candle; symbol and candle were obtained by the script.
ctx.place_trade(tradingsymbol=symbol, quantity=-1, price=candle.open)  # Sell 1 lot.
ctx.place_trade(tradingsymbol=symbol, quantity=2, price=candle.open)   # Buy 2 lots.

positions = ctx.get_positions(symbol)
if positions and positions[0].quantity != 0:
    ctx.place_trade(symbol, -positions[0].quantity, candle.open)      # Close all.
```

If a lot contains 65 units, `quantity=-65` means **65 short lots**, not one lot.
Use `get_lot_size()` for calculations such as P&L, not to convert order sizing.
For a one-lot short entered at INR 100 and closed at INR 80 with lot size 65,
realized P&L is `(80 - 100) * -1 * 65 = INR 1,300`. The engine applies this multiplier.

Prices are finite nonnegative numbers in rupees and rounded to integer paise
internally. The exact supplied price is used, even outside the candle range.
An explicit-price trade can succeed without a candle; scripts choosing OHLC
execution should check `candle != None` first. Quantity must be a nonzero integer.

There is one position per symbol per simulation. Same-direction additions update
the weighted average. Partial exits realize P&L on the closed portion and retain
the remaining average. Crossing zero closes existing exposure and holds any excess
in the same position at the trade's price. Reopening reuses that position and
preserves cumulative realized P&L. Fetch positions again after a trade: returned
position values are read-only snapshots.

For one-time entry, record a marker only after a successful trade. Do not clear
that marker when closing unless re-entry was requested. A flag meaning "currently
open" alone is insufficient: setting it false on exit can trigger another entry.
For multiple legs, retry missing exits independently so an already-closed leg
cannot prevent another leg from closing.

## Expiry selection and date ranges

An expiry object exposes only:

| Member | Meaning |
|---|---|
| `.date` | ISO expiry-date string. |
| `.underlying` | Underlying symbol string. |
| `.get_dte(date)` | Calendar days from the supplied ISO date string to expiry; negative after expiry. |

During a callback, calculate `dte = expiry.get_dte(ctx.date)`. Calendar DTE counts
weekends and holidays. The global `date.add(iso_date, days)` also uses calendar days.

### Range discovery versus nearest expiry

- `get_expiries("NIFTY", start, end)` selects **expiry dates**, not entry dates.
  For example, a January expiry can have a 45-DTE simulation start in December.
  Respect whether the user's date range constrains expiries or actual trading days.
- `get_expiries(..., expiry_type="MONTHLY")` retrieves monthly rows directly
  from PostgreSQL. Use it for a requested monthly expiry range, without asking
  the user to supply an exchange calendar.
- `get_expiries(..., expiry_type="WEEKLY")` includes monthly expiry weeks.
  Omit the optional filter (or use an empty string) to retrieve all stored types.
  Do not label an unfiltered result as monthly. Expiry objects expose no type
  attribute; do not infer expiry dates from weekday rules.
- `get_expiry("NIFTY", "MONTHLY", 0)` is callback-only and returns the nearest
  stored monthly expiry on or after `ctx.date`. Offset `1` selects the following
  expiry; `-1` selects the expiry before that base. The base must exist.
- WEEKLY selection includes monthly expiry rows so the last expiry week of a
  month is not skipped. It is not necessarily an expiry in the current calendar week.
- Caching a nearest expiry forever will not advance it after expiry. Select again
  when the trading rules require a new expiry, or simulate each explicit expiry.

For separate monthly simulations, discover the filtered range during initialize,
then clear state and simulate expiry minus 45 calendar days through each expiry.
An empty result means no matching rows are registered. Do not invent missing dates.
For intraday nearest-monthly selection, use get_expiry during the callback instead;
that is different from independent per-expiry simulations.

## Option selection

```python
symbol = ctx.option_chain(
    underlying="NIFTY",
    expiry=expiry.date,
    option_type="CE",
    filter=filter(type="delta", value=0.20),
)
```

The global `filter(type, value)` constructs a selection request, not a contract.
`option_chain()` returns a trading symbol; fetch its current candle separately.

| Filter | Value and selection |
|---|---|
| `offset` | Integer from -40 through 40. ATM is current underlying Open rounded to nearest INR 50; midpoint rounds upward. Positive increases strike; negative decreases it for either CE or PE. |
| `delta` | Absolute magnitude from 0.10 through 1 inclusive. Chooses the closest valid magnitude using current-minute underlying and option Opens and time to expiry. Use positive `0.20` for both CE and PE. |
| `price` | Constructor accepts this type, but selection is not implemented and raises an error. |

Selection reads PostgreSQL only. It never starts ingestion. Missing matching
current data or a suitable contract can return `None`; missing option-chain
availability or database errors raise errors. Offset/delta do not fall back to a
previous minute's underlying candle. Do not assume a missing price is zero.

## Candle, position, and indicator values

Candle attributes are `timestamp` (RFC3339 IST start-time string), `open`, `high`,
`low`, and `close` (numbers in rupees). At 09:30 the candle starts at 09:30, not 09:29.

| Position attribute | Meaning |
|---|---|
| `simulation_id` | String identifying the simulation in this backtest. |
| `status` | OPEN when quantity is nonzero, otherwise CLOSED. |
| `quantity` | Signed lots for options or signed units for underlyings. |
| `average_price` | Weighted entry price of current exposure, in rupees. |
| `realized_pnl` | Cumulative realized P&L in rupees across closes and reopenings. |
| `candle` | Current full candle; `None` when missing or position closed. |

Calculate unrealized P&L at a chosen price as:

```python
unrealized = (price - position.average_price) * position.quantity * ctx.get_lot_size(symbol)
```

Separately, internal P&L history marks a candle's Close only after it finishes.
At 09:18, the engine marks the 09:17 Close while exposing the 09:18 candle. Missing
completed candles retain the last mark and skip that periodic history point.
These accounting marks do not choose execution prices.

`chart.ema(tradingsymbol, period, timeframe)` is callback-only. Period is a positive
integer and timeframe must be `"5m"`. It aggregates stored one-minute data into
complete five-minute windows aligned to 09:15. At 09:20, the 09:15-09:20 candle can
contribute; it does not use the unfinished 09:20-09:25 window. This differs from
`get_candle()`, which exposes the current full one-minute OHLC.

EMA seeds from the first complete aggregated Close and updates incrementally.
It can return a value before `period` complete bars have accumulated. It returns
`None` if no complete aggregated candle is available; missing newer windows can
leave a previous EMA available. Do not assume a crossover must occur on the
current one-minute candle just because the callback ran.

## Complete example: one entry per monthly expiry

Rules: sell one lot each of the closest 20-delta CE and PE once per expiry, from
09:30 when `21 < DTE <= 45`; exit from 15:15 when `DTE <= 21`, at current Opens.
No adjustments or re-entry. Both entry candles must exist; exit legs retry
independently when their candles are missing.

Monthly expiry dates are selected from PostgreSQL for January through June 2026.
No manually supplied calendar or expiry-date guessing is needed.

```python
def initialize(ctx):
    ctx.configure()
    expiries = ctx.get_expiries(
        underlying="NIFTY", start="2026-01-01", end="2026-06-30",
        expiry_type="MONTHLY",
    )
    for expiry in expiries:
        ctx.state.clear()
        ctx.state["expiry"] = expiry
        ctx.simulate(start_date=date.add(expiry.date, -45), end_date=expiry.date)


def on_candle(ctx):
    expiry = ctx.state["expiry"]
    dte = expiry.get_dte(ctx.date)

    if dte <= 21:
        if ctx.time >= "15:15":
            for name in ["call", "put"]:
                symbol = ctx.state.get(name + "_symbol")
                if symbol == None:
                    continue
                positions = ctx.get_positions(symbol)
                if not positions or positions[0].quantity == 0:
                    continue
                candle = ctx.get_candle(symbol)
                if candle != None:
                    ctx.place_trade(symbol, -positions[0].quantity, candle.open)
        return

    if dte > 45 or ctx.time < "09:30" or ctx.state.get("entered", False):
        return

    call = ctx.option_chain("NIFTY", expiry.date, "CE", filter("delta", 0.20))
    put = ctx.option_chain("NIFTY", expiry.date, "PE", filter("delta", 0.20))
    if call == None or put == None:
        return
    call_candle = ctx.get_candle(call)
    put_candle = ctx.get_candle(put)
    if call_candle == None or put_candle == None:
        return

    ctx.place_trade(call, -1, call_candle.open)
    ctx.place_trade(put, -1, put_candle.open)
    ctx.state.update({"entered": True, "call_symbol": call, "put_symbol": put})
```

The dates above constrain expiries; simulation includes the preceding 45 days.
Entry at or below 21 DTE is deliberately excluded, even if no earlier data exists.
If exit candles never become available before simulation ends, exposure remains
open. There is no guaranteed or automatic liquidation.

## Complete example: intraday one-lot ATM short call

Rules: one entry per day from 09:30, nearest weekly expiry including monthly weeks,
exit from 15:15. Both executions use current Open. Each day has fresh execution
state; weekends/holidays with no session data are skipped by the engine.

```python
def initialize(ctx):
    ctx.configure()
    for i in range(181):
        day = date.add("2026-01-01", i)
        ctx.state.clear()
        ctx.simulate(start_date=day, end_date=day)


def on_candle(ctx):
    if ctx.time >= "15:15":
        symbol = ctx.state.get("symbol")
        if symbol != None:
            positions = ctx.get_positions(symbol)
            candle = ctx.get_candle(symbol)
            if positions and positions[0].quantity != 0 and candle != None:
                ctx.place_trade(symbol, -positions[0].quantity, candle.open)
        return

    if ctx.time < "09:30" or "symbol" in ctx.state:
        return
    expiry = ctx.get_expiry("NIFTY", "WEEKLY", 0)
    if expiry == None:
        return
    symbol = ctx.option_chain("NIFTY", expiry.date, "CE", filter("offset", 0))
    if symbol == None:
        return
    candle = ctx.get_candle(symbol)
    if candle == None:
        return
    ctx.place_trade(symbol, -1, candle.open)
    ctx.state["symbol"] = symbol
```

Scheduled exits run before entry logic, so entry is not attempted after exit time.
A missing exit candle is retried each minute through the final callback at 15:29.
Daily simulations isolate results; they do not create an exit if every retry fails.

## Before producing a strategy

Check the requested behavior against this reference:

- Use quantities in lots for options and rupees for prices.
- Distinguish expiry-range selection from simulation/trading-date boundaries.
- Reset state explicitly where the strategy calls for independent runs.
- Make entries one-time unless re-entry is explicitly requested.
- Preserve the requested entry and exit time comparisons.
- Check missing entry data, and allow independent retries of missing exits.
- Put mandatory exits ahead of indicator/selection guards that could return early.
- Use only available attributes and arguments. If a required capability or input
  is absent, identify that gap rather than inventing a method or exchange date.
