# Market data and indicators

Topic: `market_data`. The callback passed to ctx.simulate receives ctx, not an
instrument candle. Each callback represents one minute in Asia/Kolkata.

Before choosing instruments or dates, call the MCP tool
`get_available_instruments()` for current database coverage. Range boundaries
do not guarantee every candle exists. Known contracts can have zero candles or
missing minutes; no data is fetched automatically during a backtest.

## ctx.get_candle(tradingsymbol) -> candle or None

Read current one-minute OHLC. Required `tradingsymbol: str` identifies a stored
underlying or option; no defaults. Callback-only. Metadata resolves underlyings
first, then option contracts, using exact stored symbols. No external ingestion.

Returns a frozen candle snapshot with exactly these attributes:

| Attribute | Type | Meaning |
|---|---|---|
| timestamp | str | Start time in RFC3339 IST, e.g. 2026-01-01T09:19:00+05:30. |
| open, high, low, close | float | Prices in rupees. |

At ctx.time "09:19", it exposes **09:19–09:20**, not the previous completed minute.
There is no volume, start_time, timeframe, instrument metadata, or history attribute.
A missing current row returns None; no prior/later candle is substituted.
Errors: outside callback, wrong arguments, unknown symbol, or database/scan failure.

```python
# Callback fragment.
candle = ctx.get_candle(tradingsymbol="NIFTY")
if candle != None:
    opening_price = candle.open
```

An open position also exposes a snapshot through position.candle, loaded before the
callback. It is None when that current minute is missing or the position is closed.
Get fresh position values after a trade; see [trading](trading.md).

## Candle freedom, look-ahead, and intrabar responsibility

Full OHLC is visible at the minute's start. High, Low, and Close would not yet be
known in live trading. Lab does **not** prevent look-ahead bias. A Close-derived
signal filled at that same candle's Open uses information from later in the minute;
the script must choose a chronological model explicitly.

The engine does not emit intrabar ticks, infer whether High or Low happened first,
process stops, or choose prices. A strategy can assume Open, nearer extreme,
other extreme, Close, but that path is a **script assumption**, not engine behavior.
Multiple immediate trades, including entry and exit, can occur in one callback;
all are stamped with the same simulation minute, even at a supplied Close price.

The clock advances through gaps. Missing candles return None; unknown instruments
or operational errors abort execution. Scripts choose whether to skip, retry,
or explicitly trade at a numeric price. A numeric-price trade has no guarantee
that any historical transaction occurred at that price.

## chart.ema(tradingsymbol, period, timeframe) -> float or None

EMA of completed aggregated closes; callback-only. All parameters required:

| Parameter | Type | Constraint |
|---|---|---|
| tradingsymbol | str | Nonblank stored symbol; underlying or option history. |
| period | int | Positive; alpha = 2 / (period + 1). |
| timeframe | str | "5m" or "15m". |

No defaults. Returns a rupee value, or None when no complete bar of the requested timeframe has
ever initialized this EMA. Unknown symbols with no history also produce None
(the indicator query does not independently validate instrument existence).
Errors: invalid arguments, unsupported timeframe, outside callback, DB failures.

```python
# Callback fragment.
fast = chart.ema(tradingsymbol="NIFTY", period=9, timeframe="5m")
slow = chart.ema("NIFTY", 21, "5m")
if fast != None and slow != None:
    difference = fast - slow

ema15 = chart.ema("NIFTY", 9, "15m")
```

- Aggregates stored one-minute rows into 09:15-aligned session windows. Only a
  window containing all 5 or 15 consecutive minutes, respectively, contributes; incomplete windows
  are skipped, never filled. Pre/post-market rows are ignored.
- Uses windows whose end <= ctx's full simulation timestamp. At 09:20 it can use
  09:15–09:20; at 09:19 it cannot. Current-minute get_candle has different semantics.
- For "15m", windows are 09:15-09:30, 09:30-09:45, etc. At 09:30 the first
  window contributes; at 09:15 only earlier sessions' completed bars can contribute.
- Seeds from the earliest complete stored bar's Close, **not** an SMA of period bars.
  Uses all available preceding history, even before the simulation's start date.
  It may be available at 09:15 and before period bars have accumulated.
- EMA continues across sessions; it does not reset each day in one simulation.
  Skipped or missing newer bars leave the last EMA available; a non-None value
  is not proof that a fresh bar or crossover occurred on this callback.
- Values are cached per symbol/period/timeframe per simulation and advanced
  incrementally. Source one-minute history is cached in the repository per
  symbol, including empty results, and is not refreshed after later ingestion.

[Lifecycle and callback order](../lifecycle.md)
