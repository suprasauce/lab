# Available instruments and historical coverage

Topic: `data_availability`. Database snapshot checked on **2026-12-10**.
This chapter describes data stored in Lab, not a provider's advertised history.
Coverage is static documentation; later ingestion can change these ranges.

## Supported underlying and timeframe

| Underlying symbol | Stored candle timeframe | First stored candle (IST) | Last stored candle (IST) |
|---|---|---|---|
| `NIFTY` | `1m` | 2018-12-17 09:15 | 2026-11-23 15:29 |

`NIFTY` is the only underlying currently registered in this database. Use this
exact symbol in scripting APIs; do not assume other indices, stocks, or futures
have data. Simulation callbacks use one-minute data; indicator aggregation does
not imply that other candle timeframes are stored.

## NIFTY option expiry coverage

| Stored expiry type | First expiry | Last expiry | Rows | Marked fetched |
|---|---|---|---:|---:|
| MONTHLY | 2019-01-31 | 2026-11-23 | 95 | 95 |
| WEEKLY | 2019-02-14 | 2026-11-17 | 313 | 313 |

These are **expiry dates**, not the earliest/latest option candle timestamps.
All 408 stored expiry rows are marked `option_chain_fetched = true` in this
snapshot. A monthly date is stored once as MONTHLY; weekly expiry lookup also
includes monthly dates. Discover exact dates with `ctx.get_expiries` or
`ctx.get_expiry` rather than constructing dates from a weekday rule.

Option ingestion requests **expiry minus 45 calendar days through expiry,
inclusive** (46 calendar dates). It does not guarantee that a contract has data
throughout that range. Do not assume option coverage beyond 45 DTE.
For example, January 2019 expiry simulations can start in December 2018.

## What availability does and does not mean

- An expiry metadata row alone does not establish candle coverage.
- A fetched flag records successful ingestion of available provider history;
  it does not prove every contract or minute has candles.
- A contract can exist with **zero candles**. Other contracts can start later,
  have missing minutes or entire missing sessions, or contain zero-volume rows.
- The underlying's first/last stored timestamps are range boundaries, not a
  guarantee of uninterrupted trading-day or minute coverage.
- Delta selection considers only contracts with an option candle for the current
  simulation minute. Offset selection can return a stored symbol with no candle.
  Always check `ctx.get_candle(symbol) != None` when using candle-based prices.
- Lab reads stored data and does not fetch missing history during a backtest.
  An unknown instrument raises an error; a known instrument's missing candle
  returns `None`. Scripts should skip missing entries and retry exits as needed.

## Choosing a backtest range

For the current dataset, target NIFTY expiries from January 2019 through November
2026, selecting actual stored dates. For direct underlying simulations, stay
within the underlying candle range above. Later requested dates do not create
market data; do not interpret absent trades as evidence that no signal occurred.
No script API returns this coverage snapshot or the ingestion flag directly.

See [option chain](option_chain.md) for expiry discovery and selection rules,
[market data](market_data.md) for missing-candle behavior, and
[lifecycle](lifecycle.md) for session handling.
