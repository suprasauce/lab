# Backtest diagnostics

On the performance-testing branch, enable worker profiling before starting the
server:

```powershell
$env:LAB_PROFILE_DIR = 'D:\lab_go\.cache\profiles'
go run .
```

Submit a backtest normally. Each processed job writes
`backtest_<id>.timings.json` and, when the process-wide CPU profiler is available,
`backtest_<id>.cpu.pprof`. Unset `LAB_PROFILE_DIR` to disable profiling.

Timing reports include job fetch, script compilation, execution, JSON formatting,
and persistence. Repository timings include database waits, row transfer,
scanning, and method overhead; they are not PostgreSQL-only execution times.
Repository and delta timings are nested within the execution stage: do not add
them to stage totals. Delta timing covers candidate calculations after the
candidate query, not that query itself.

CPU profiles and allocation counters cover the process, so run benchmarks in
isolation. CPU sampling and timing add diagnostic overhead. Only one job can own
CPU profiling at a time; other jobs still run and record their own timings.
Allocated bytes are cumulative allocation traffic during the job, not retained
RAM or peak memory. The ending heap figure is not a post-GC live-heap measurement.

Inspect a profile using the corresponding executable:

```powershell
go tool pprof -top path\to\server.exe .cache\profiles\backtest_123.cpu.pprof
```

The script, execution rules, queries, worker count, and stored result format are
unchanged by these diagnostics.
