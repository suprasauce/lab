# Lab strategy programming guide

Topic: `overview`.

This is the reference for writing Starlark strategies for Lab's current Go engine.
Read the relevant chapters before generating or changing a strategy. Use the APIs
and units documented here rather than assumptions from Python, brokers, or other
backtesting platforms.

Call the MCP tool `get_available_instruments()` before choosing instruments and
backtest dates; it returns current stored coverage rather than a static snapshot.

## Chapters

| Topic | Chapter | Read when |
|---|---|---|
| `overview` | This chapter | Starting a strategy; choosing what to read next. |
| `language` | [Language](language.md) | Learning Starlark syntax, functions, and supported values. |
| `lifecycle` | [Lifecycle](lifecycle.md) | Defining run, simulations, callbacks, dates, and state. |
| `market_data` | [Market data](market_data.md) | Reading OHLC, handling missing candles, or using EMA. |
| `trading` | [Trading](trading.md) | Sizing trades, choosing prices, inspecting positions, or calculating P&L. |
| `option_chain` | [Option chain](option_chain.md) | Finding expiries and selecting option contracts. |
| `results` | [Results](results.md) | Nested trades, final position P&L, and per-position realized_pnl_history and unrealized_pnl_history arrays. |
| `research_guidelines` | [Research guidelines](research_guidelines.md) | Keeping initial analysis concise and offering deeper exploration on request. |
| `examples` | [Examples](examples.md) | Adapting complete monthly or intraday strategies. |

Suggested reading order: language, lifecycle, market_data, trading, then
option_chain for options strategies. Read examples after the relevant reference
chapters; an example's entry and exit rules are not engine defaults.

A strategy defines `run(ctx)`, which calls
`ctx.simulate(start_date, end_date, on_candle=trade)`. The callback may have any
name. It reads the current minute's full OHLC and executes immediate trades at
script-chosen prices. The script controls signals, entry, exits, and intrabar
ordering; Lab supplies historical data and maintains positions and results.

Contracts below use str/int/float/None as Starlark types. All arguments are required unless a default is explicitly shown. "Callback-only" means inside the function passed as on_candle, including helpers it calls. Missing data and operational errors are distinguished per function.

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
