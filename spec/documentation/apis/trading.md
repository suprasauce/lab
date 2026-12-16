# Trades, positions, and pricing

Topic: `trading`. All three functions below require an active simulation callback.
All parameters are required; there are no defaults. Positional and keyword calls
are supported. Incorrect arguments or repository failures abort the backtest.

## place_trade(tradingsymbol, quantity, price) -> str

Execute immediately at the supplied price; return the recorded trade ID.

| Parameter | Type | Meaning |
|---|---|---|
| tradingsymbol | str | Nonempty exact stored underlying or option symbol. |
| quantity | int | Nonzero signed 64-bit quantity: positive buys, negative sells. Options use lots; underlyings use units. |
| price | int or float | Finite nonnegative rupees; price * 100 must be < 2^63. Rounded to nearest paise, with positive halfway values rounded up. |

The engine resolves underlyings first, then option contracts. Unknown symbols
raise errors. There is no order queue, pending fill, side argument, liquidity,
margin, brokerage, slippage, or candle-range price check. The paise-rounded supplied
price is used, even outside OHLC. An explicit-price trade can succeed with no
current candle, but metadata and any necessary candle query must not fail.

Each call records one execution with its full signed quantity, including when it
partially closes or reverses exposure. IDs are "simulationID/sequence", e.g. "1/1";
sequence starts at 1 per simulation, not globally. Timestamp is the callback's
minute, regardless of whether price came from Open, High, Low, or Close. No trade
object is returned, and there is no script API for retrieving trades by ID.

```python
# Callback fragment: one NIFTY unit round trip, without repeated entries.
if not ctx.state.get("entered", False):
    candle = chart.get_candle("NIFTY")
    if candle != None:
        trade_id = place_trade(tradingsymbol="NIFTY", quantity=1, price=candle.open)
        ctx.state["entered"] = True
```

Multi-leg calls are sequential, not atomic. If a later leg fails, the earlier
trade already changed the execution; the worker records a failed backtest rather
than committing successful result output. Check both entry candles before trading.

## get_positions(tradingsymbol) -> list[position]

Required `tradingsymbol: str`, no default. Returns [] if never traded in this
simulation, otherwise a one-element list containing that symbol's position,
including if closed. It does not resolve the symbol or require a DB lookup;
an unknown/untraded symbol also returns []. There is no all-positions overload.

Position snapshots are frozen and expose exactly:

| Attribute | Type | Meaning |
|---|---|---|
| simulation_id | str | Simulation ID within this backtest. |
| status | str | "OPEN" when quantity != 0, otherwise "CLOSED". |
| quantity | int | Current signed lots (options) or units (underlyings). |
| average_price | float | Weighted entry price in rupees; retained on a full close. |
| realized_pnl | float | Cumulative realized rupee P&L across closes/reopens. |

Use `chart.get_candle(symbol)` to read the current candle separately.
Call `get_positions(symbol)` again after a trade to refresh the snapshot.

```python
# Callback fragment: close all exposure at current Open, retrying missing candles.
positions = get_positions(tradingsymbol="NIFTY")
candle = chart.get_candle("NIFTY")
if positions and positions[0].quantity != 0 and candle != None:
    place_trade("NIFTY", -positions[0].quantity, candle.open)
```

## instrument.get(tradingsymbol) -> instrument

Pass a trading symbol during a callback to get a read-only snapshot. The lookup
requires neither a position nor a candle. Unknown symbols and database failures
raise errors. Reading the snapshot's attributes makes no further database calls.

| Attribute | Type | Meaning |
|---|---|---|
| trading_symbol | str | Exact trading symbol. |
| lot_size | int | Units per lot for the option expiry, or 1 for an underlying. |
| is_option | bool | True for an option contract and False for an underlying. |

```python
# Callback fragment.
asset = instrument.get(tradingsymbol="NIFTY")
units_per_lot = asset.lot_size  # 1
```

## Position accounting

One position per exact trading symbol per simulation, reused after closing:

- Same-direction additions update weighted average, rounded to nearest paise.
- Opposite-direction trades realize P&L on min(existing size, trade size).
  Partial closes preserve the remaining average price.
- Full closes set quantity to zero; average_price is retained.
- Excess opposite quantity reverses the same position; residual average is the
  new trade price. Reopening a closed position also sets a new average.
- Realized P&L remains cumulative. Multiple symbols have separate positions.

For signed closed quantity q, realized P&L is
`(exit_price - average_price) * q * multiplier`, where multiplier is option lot
size or 1 for an underlying. To sell one option lot, pass `quantity=-1`.

Unrealized P&L at a script-chosen price can be calculated as follows:

```python
# Calculate P&L at the current candle's close.
symbol = "NIFTY"
positions = get_positions(symbol)
candle = chart.get_candle(symbol)
if positions and positions[0].quantity != 0 and candle != None:
    position = positions[0]
    asset = instrument.get(symbol)
    unrealized = (candle.close - position.average_price) * position.quantity * asset.lot_size
```

Internal accounting marks the previous completed candle Close, not the callback's
current Close. Missing completed candles retain the previous unrealized mark;
closed positions have zero unrealized P&L. New positions start with zero unrealized
P&L. These marks do not control execution prices. Each advance records a combined
[timestamp, realized_pnl, unrealized_pnl] point only when either value changes. Initial zero
values are omitted, but transitions back to zero are recorded. Missing data keeps
the previous mark without duplicating history. Trades do not append points;
multiple same-callback trades are sampled together at the next advance. Histories
are not exposed to scripts. Reopening retains cumulative realized P&L and histories.
See [results](../results.md).

A one-time entry marker must survive closing to prevent re-entry. Retry each leg's
exit independently; no automatic liquidation occurs at expiry or simulation end.
