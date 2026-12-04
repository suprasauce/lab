# Implementation observations requiring separate decisions

These are observations from source, not additional script features or promises.
No implementation changes were made during this documentation audit.

| Observation | Source | Consequence |
|---|---|---|
| Session calendar is fixed to underlying ID 1. | engine/engine.go: simulateRange | Trading another instrument still depends on NIFTY data; partial NIFTY days generate all 375 callbacks. |
| Full current OHLC is exposed at the minute start. | engine/execution.go: GetCandle | Deliberate strategy freedom permits look-ahead; live-equivalent signal/fill ordering is not enforced. |
| Indicator history is cached indefinitely, including empty results. | repository/indicator.go | New ingestion after the first read is invisible through the same repository; no refresh API. |
| Numeric accounting uses signed int64 without overflow guards on quantity arithmetic/P&L. | engine/execution.go: PlaceTrade | Extreme quantities, including minimum int64 absolute-value handling, can overflow despite argument validation. Use realistic sizes. |
| Unrealized accounting is not immediately recomputed for same-direction added exposure. | engine/execution.go: PlaceTrade | The unrealized P&L value retains the prior mark until a later completed-candle update; partial closes scale that mark proportionally. |
| Callback errors still say on_candle even when the function has another name. | scripting/script.go and scripting adapters | Interpret on_candle errors as the active simulation callback, not a required global function name. |
| No Starlark step limit or thread cancellation wiring is configured. | scripting/script.go, worker/pool.go | A computation-heavy script can monopolize the single worker; client disconnect does not stop a queued job. |
| Multi-leg execution has no rollback, and failed runs persist only the error. | engine/execution.go; worker/pool.go | Earlier leg effects exist in the in-memory failed execution, but partial results are not persisted as success. |

These items should be reviewed before changing behavior. In particular, do not
"correct" OHLC timing in generated scripts by assuming
engine functionality that does not exist.

[Documentation index](overview.md)
