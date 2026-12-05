# Backtest 372 performance diagnosis

Date: 5 December 2026. Branch: `perf/backtest-profiling`. Diagnosis only; no optimizations.

## Method

Ran the exact stored script from backtest 372 through the real worker, three times sequentially in an isolated diagnostic process with one worker. The process reused one repository and DB pool. CPU sampling and context-scoped timings were enabled. These runs created backtest rows 375, 376, and 377. Each saved results JSON equals backtest 372 using PostgreSQL JSONB equality, including all trades, positions, and P&L history. Each has 268,088 history points and 12,694,875 bytes of PostgreSQL JSON text. Queue waiting time is excluded.

| Run / backtest | Total (s) | Execution (s) | Option candle lookups (s) | JSON serialization (s) | Persist results (s) |
|---|---:|---:|---:|---:|---:|
| 375 | 161.831 | 161.090 | 155.368 | 0.292 | 0.448 |
| 376 | 166.197 | 165.484 | 159.771 | 0.281 | 0.430 |
| 377 | 159.004 | 158.249 | 153.070 | 0.291 | 0.465 |

## Finding

Average total processing time: **162.344 seconds**. Option candle retrieval accounts for **156.069 seconds (96.13%)**. Each run invokes `GetOptionCandles` **1,002,664 times**, averaging about **155.7 microseconds per call**. This timing includes database wait/round trip, row transfer/scanning, and repository overhead; it is not a PostgreSQL-only execution-time measurement.

The path is `Execution.advance` or a script `ctx.get_candle` call -> `Execution.GetCandle` -> `currentCandle` -> `instrumentCandles` -> `Repository.GetOptionCandles`. Every invocation performs a SQL query. Instrument metadata is cached, but current candles are not reused across calls. The script calls `get_candle` repeatedly during management and closing, including some calls for already-closed positions. This compounds the engine's own per-minute lookups.

Delta candidate queries occur only **77 times per run**, averaging **0.234 seconds** in total. Delta calculations average **0.004915 seconds**. Repeated delta selection is not the bottleneck for this particular script.

Formatting JSON averages **0.288 seconds**; persistence averages **0.448 seconds**. Neither explains the multi-minute runtime.

CPU profiles support the same finding: the candle lookup/database driver path dominates sampled CPU. Wall-clock timings identify the main cost more directly because waiting is not fully represented in CPU samples. Nested metrics overlap; do not sum repository times and execution-stage times.

## Allocation observations

Each run cumulatively allocates approximately 2.96 GB. This is allocation traffic over the run, not simultaneous RAM usage or proof of a leak. The ending sampled Go heap allocation was approximately 58 MB; this is not a peak or forced-GC live-heap measurement. The original timing reports used the field name `heap_in_use_bytes` for `HeapAlloc`; the source now uses the accurate name `heap_alloc_bytes`.

## Validation and artifacts

- All three jobs COMPLETED and stored results match backtest 372 exactly.
- `go test ./...` encounters the existing `TestStartRunsTwoWorkersOnce` mismatch: it assumes two workers while the branch is configured with one. Worker configuration and the test were left unchanged.
- Raw timing JSON, CPU profiles, benchmark executable, temporary runner, and run log are under `.cache/perf372/` (gitignored).
- Enable diagnostics on server startup using `LAB_PROFILE_DIR`; see [diagnostic instructions](README.md).
- No trading logic, selection behavior, query SQL, caching policy, worker count, or results format was optimized.

## Follow-up: current-minute execution candle cache

After the baseline diagnosis, the approved cache was added to Execution. It
reuses each requested symbol's candle (including missing results) until the next
advance. Repository methods, SQL, delta selection, and trading rules are unchanged.

One follow-up run, backtest 378, completed in **98.075 seconds**, versus the
baseline mean of 162.344 seconds (approximately **40% shorter**). Option-candle
lookups fell from **1,002,664 to 534,709** (approximately **47% fewer**). These
lookups still consumed 91.632 seconds. This is one observed follow-up, not a
universal speedup guarantee.

Stored results are exactly equal to backtest 372 using JSONB equality, including
all 268,088 history points. Artifacts are under `.cache/perf372-cache/`.
Focused cache tests cover present/missing candles, reuse across advance/script/
trade paths, clock/session invalidation, execution isolation, error retries,
and completed-candle accounting. Engine and scripting race tests pass. All tests
except the unchanged two-workers-versus-one-worker test pass.

## Follow-up: single daily execution candle cache

The approved daily cache replaces the per-minute cache entirely. Its shape is
`map[string]map[time.Time]*models.Candle`, scoped to one execution and one date.
On first symbol access, existing repository methods load [midnight, next midnight)
for the current IST date. This preserves any current-time candle at 15:30 too.
Only the exact simulation-minute candle is returned; future rows loaded internally
are not returned early. Timestamp keys normalize to the market location. Empty
days and missing minutes cause no repeated fetch; database errors are not cached.
The map clears on a date change, preserving position candle references for the
existing completed-candle P&L update.

| Backtest | Total processing (s) | Option-candle query count | Option-candle retrieval (s) |
|---|---:|---:|---:|
| 379 | 5.292 | 1,457 | 1.302 |
| 380 | 5.704 | 1,457 | 1.330 |
| 381 | 6.076 | 1,457 | 1.373 |

Mean observed processing: **5.690 seconds**, about 94% shorter than the per-minute
cache run (98.075 seconds) and 96.5% shorter than the original mean (162.344 seconds).
The third follow-up overlapped validation tests, so these are observational timings,
not a strictly controlled speedup guarantee. Each run allocated about 1.27 GB
cumulatively; this is not peak RAM. All three COMPLETED results match backtest
372 exactly, including every trade, position, and P&L history point. Artifacts:
`.cache/perf372-daily/`.

Validation: suite passes with `TestStartRunsTwoWorkersOnce` excluded for its existing
worker-count mismatch. Engine, scripting, and worker race tests pass with the same
exclusion. Updated cache tests enforce a single fetch across minutes, missing
minutes/days, UTC-to-IST key matching, independent executions, session rollover,
error propagation/retry, and unchanged completed-candle accounting. Worker SQL mocks
now expect a single daily candle query.
