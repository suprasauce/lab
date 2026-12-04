# Lab MCP server

Transport: Streamable HTTP at `http://localhost:8080/mcp`.

## submit_backtest

Submit a Starlark strategy for asynchronous execution by the existing worker.

Arguments:

```json
{"script":"def run(ctx):\n    ctx.simulate(start_date=\"2026-01-01\", end_date=\"2026-01-01\", on_candle=trade)\n\ndef trade(ctx):\n    pass\n"}
```

`script: str` is required, has no default, and must contain non-whitespace text. No other arguments are accepted.
The exact script is saved in PostgreSQL under the hardcoded user ID `1`.
The tool does not compile or execute the script during submission.

Successful structured tool output:

```json
{"id":"123"}
```

The ID identifies the saved, queued backtest, not a completed result. The worker
executes the script and stores COMPLETED results or a FAILED error in `lab.backtests`.
Two workers process jobs from the shared in-memory queue. The queue starts empty;
pending jobs are not recovered on server startup. Execution continues independently
of the submitting client's connection after the job has been queued.

Invalid arguments are rejected. Submission failures return an MCP error; internal
database details are logged server-side. Script errors are recorded by the worker.

No authentication or user-ID header is required; user ID `1` must exist in the
database. Result lookup is scoped to the same configured user as submission.

## get_backtest_results

Read a saved backtest's status and results without executing it again.
Required `id: str` is a positive signed-64-bit database ID returned by
submit_backtest. No default or other arguments.

```json
{"id":"123"}
```

Successful responses are MCP structured content (also returned as JSON text):

```json
{"id":"123","status":"PENDING"}
```

PENDING covers both queued and executing jobs; call again later. No RUNNING state.

```json
{"id":"123","status":"COMPLETED","results":{"simulations":[{"id":"1","positions":[]}]}}
```

COMPLETED returns the stored results unchanged, including older result formats.
It does not recalculate trades, P&L, or regenerate results.

For new backtests, results contains only a simulations array, with no summary or
top-level positions/trades. Each simulation has id, positions, and an aggregate pnl_history array of
three-element points. Positions contain final realized_pnl/unrealized_pnl and
their own trades arrays, with no per-position history. Simulation IDs are not
repeated on positions or trades. History format:

```json
{
  "pnl_history": [
    ["2026-01-01T09:31:00+05:30", 0.00, 10.00],
    ["2026-01-01T09:32:00+05:30", 20.00, -5.00]
  ]
}
```

The order is [timestamp, realized_pnl, unrealized_pnl]. Timestamps are RFC3339 IST;
P&L values are rupee numbers. Empty history is []. Points sum realized and unrealized P&L across all positions once per advance, before
the strategy callback, including the final 15:30 advance. They are not intrabar
ticks or points created per trade. Missing completed candles retain the previous
unrealized mark. Final position P&L fields remain separate. Advances before any trades record zeros; closed positions still contribute realized P&L.
Read get_documentation(topic="results") for the complete result contract. Older
records may omit this field; the tool does not backfill their histories.

```json
{"id":"123","status":"FAILED","error":"Execution failure details"}
```

FAILED is a successful retrieval with the stored execution error, not a pending
job or MCP tool failure. Results are included only for COMPLETED; error only for
FAILED. A completed record missing results is a retrieval error, not PENDING.

Invalid arguments are rejected. Unknown IDs and records belonging to another
user return a "backtest not found" tool error. Database or inconsistent-record
failures return a generic tool error and are logged server-side. Only id, status,
and the applicable results/error field are returned; script is not included.

## get_documentation

Read one chapter of Lab's strategy programming guide before creating or modifying
a script. Start with overview, then retrieve the relevant reference chapters.

Optional `topic: str` defaults to `"overview"` when omitted. Topic names are
case-sensitive: overview, language, lifecycle, market_data, trading, option_chain,
results, examples. No other arguments are accepted.

```json
{"topic":"trading"}
```

Returns one MCP text content item containing the requested Markdown chapter, not
the whole guide or a JSON wrapper. Invalid topics return an error listing valid
topics; invalid argument types and extra arguments are rejected.
Documents are embedded in the Go executable,
so documentation changes require rebuilding/restarting the server. This tool
does not access the database, execute scripts, or submit jobs.

See [the programming guide](documentation/overview.md) for strategy authoring and [results](documentation/results.md) for persisted output.
