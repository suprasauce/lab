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
Pending jobs are recovered on server startup. Execution continues independently
of the submitting client's connection after the job has been queued.

Invalid arguments are rejected. Submission failures return an MCP error; internal
database details are logged server-side. Script errors are recorded by the worker.

There are no status or result retrieval tools yet. No authentication or user-ID
header is required; user ID `1` must exist in the database.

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
