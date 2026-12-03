# Lab MCP server

Transport: Streamable HTTP at `http://localhost:8080/mcp`.

## submit_backtest

Submit a Starlark strategy for asynchronous execution by the existing worker.

Arguments:

```json
{"script":"def initialize(ctx):\n    ctx.configure()\n\ndef on_candle(ctx):\n    pass\n"}
```

`script` is required and must be a non-empty string. No other arguments are accepted.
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

See [the Starlark API reference](starlark-api.md) for strategy authoring.
