# Documentation audit and validation

This is an audit record, not a scripting API. Reviewed 2026-12-04.

## Source coverage

- scripting/: loader/run lifecycle, context attributes, argument unpacking,
  candle/position snapshots, expiry objects, filters, trades, EMA, date helpers,
  and associated tests.
- engine/: session calendar, minute advances, instrument resolution, immediate
  trades, partial closes/reversals, and P&L updates.
- repository/: expiry queries, candle intervals, indicator cache, chain status,
  trading-symbol lookup, and delta candidates.
- optionchain/: offset/delta/price dispatch, rounding, candidate ordering,
  implied volatility and Black–Scholes constants.
- models/, utils/json.go: trade validation, position fields, result serialization.
- main.go, controller/, service/, worker/: MCP tool, argument schema, fixed user
  ownership, queueing, execution, recovery, and failure persistence.
- Installed Starlark dependency: default syntax options and built-in availability.

## Example validation

Nineteen examples (all Python fences and the script in the MCP JSON example) were
compiled with scripting.LoadSource and executed using scripting.Script.Run and
the actual Go engine. Callback fragments were wrapped in a run function and
simulation callback. No engine or application source was changed.

The temporary harness used a SQL driver providing deterministic synthetic candles,
underlying/contract metadata, expiry rows, and chain availability. It exercised
the complete monthly example with two matching monthly expiries and the intraday
example with all 181 requested daily simulations. Other examples covered state,
date helpers, EMA, position lookup, immediate trades, and contract selection.

All 19 passed. Local Markdown links were also verified. This is synthetic execution,
not a production-database backtest, broker comparison, or verification of historical
availability. No example remained uncompiled or unexecuted; real-data numerical
outcomes were not validated.

Potential implementation concerns are recorded separately in
[implementation observations](implementation_notes.md), without changing behavior.

[Documentation index](overview.md)
