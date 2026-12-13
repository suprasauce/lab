# Lab MCP server

Transport: Streamable HTTP at `http://localhost:8080/mcp`.

## get_available_instruments

No arguments. Read current PostgreSQL instrument coverage before choosing backtest
dates. Returns `instruments`, each with `symbol`, `available_from`, `available_to`,
and `options`. Outer ranges are stored 1-minute underlying candle dates in IST;
each options entry has `type` (MONTHLY or WEEKLY) and a range of expiry dates
marked `option_chain_fetched=true`. These are different kinds of ranges.

Example shape (illustrative dates):

```json
{"instruments":[{"symbol":"NIFTY","available_from":"2018-12-17","available_to":"2026-12-08","options":[{"type":"MONTHLY","available_from":"2019-01-31","available_to":"2026-11-23"},{"type":"WEEKLY","available_from":"2019-02-14","available_to":"2026-12-08"}]}]}
```

Only underlyings with stored 1-minute candles are included, with non-null date
ranges. Options is `[]` if no expiry is marked fetched; no eligible instruments returns
`{"instruments":[]}`. Sorted by symbol, then option expiry type. Ranges do not
guarantee every minute/contract exists or that there are no unfetched expiries
between boundaries. No timeframe fields, individual contracts, or external
ingestion. Database failures produce a tool error without internal details.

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

## get_backtest_status

Read the saved backtest ID, status, and execution error when failed. Required `id: str` is a positive
signed-64-bit database ID. No other arguments or defaults.

```json
{"id":"123"}
```

PENDING and COMPLETED output contain exactly these two fields:

```json
{"id":"123","status":"COMPLETED"}
```

Status is PENDING (queued or executing), COMPLETED, or FAILED. Poll again later
while PENDING; there is no callback, RUNNING state, or automatic result delivery.
FAILED also includes `error` when a nonempty saved failure message exists:

```json
{"id":"123","status":"FAILED","error":"option chain not available for NIFTY expiry 2026-12-15"}
```

Missing/empty saved errors are omitted. This tool never returns results or script.
SQL extracts only the failure message for FAILED rows rather than returning the
full results JSON to the application.

## get_backtest_script

Retrieve the exact script saved with a backtest. Required `id: str` is a positive
signed-64-bit database ID. No defaults or other arguments.

```json
{"id":"123"}
```

Returns only these fields as structured content (also JSON text):

```json
{"id":"123","script":"def run(ctx):\n    pass\n"}
```

Available for PENDING, COMPLETED, and FAILED backtests. Source comes directly
from `lab.backtests.script`, preserving whitespace and content; no current strategy
is fetched. The tool neither compiles nor executes the script, loads results,
modifies records, or queues work. An empty saved script is returned as an empty
string. Access uses the same configured-user scope as the other backtest tools.
Invalid IDs/arguments are rejected. Missing or another user's record returns
"backtest not found". Database failures are logged server-side and return
"failed to retrieve backtest script" without internal database details.

## query_backtest_results

Execute a jq expression against the stored JSON of a COMPLETED backtest.
Required arguments: `id: str` (positive signed-64-bit ID) and `query: str`
(non-whitespace jq expression). No defaults or other arguments.

```json
{"id":"123","query":".simulations[] | {id, position_count: (.positions | length)}"}
```

```json
{"results":[{"id":"1","position_count":2}]}
```

The query root is the saved results object, without an id/status wrapper.
`results` is always an array of all values emitted by jq: an expression that
emits an array produces one nested array; `empty` returns `{"results":[]}`;
`null` returns `{"results":[null]}`. Projections, filtering, arithmetic, sorting,
and reductions are supported by the embedded gojq library. Financial calculations
and their interpretation belong to the client; the server adds no financial rules.

Keep initial analysis concise and suggest deeper exploration instead of automatically
performing it. Read get_documentation(topic="research_guidelines") for the client analysis
and presentation guidance; no fixed response template is required.

Queries do not change stored results. Older JSON formats remain unchanged.
Read get_documentation(topic="results") for the current simulation/position/trade
structure and history semantics. Each position has separate `realized_pnl_history`
and `unrealized_pnl_history` arrays of [timestamp, value] in rupees. Each records
only changes at advance; empty means zero and values carry forward. Merge their
timestamps to reconstruct total P&L. Older stored formats are not migrated.
Request only necessary fields or aggregates.

The query operation has a five-second context timeout and limits output to 1000
emitted values and 64 KiB of encoded JSON array data. Exceeding a limit returns an
error, never partial results. These limits do not bound intermediate allocations:
the full stored JSON is loaded and decoded in server memory. No filesystem module
loader, environment loader, external inputs, or custom I/O functions are configured.

Invalid jq, runtime errors, cancellation, missing results, and non-COMPLETED status
return tool errors. Both lookup tools enforce the configured user scope; unknown
or another user's IDs return "backtest not found". Database errors return generic
tool errors. Use get_backtest_status to retrieve saved FAILED execution errors.

After submit_backtest, poll get_backtest_status until COMPLETED or FAILED.
After COMPLETED, call query_backtest_results for the requested data; never
resubmit a script merely to check progress.

## get_documentation

Read one chapter of Lab's strategy programming guide before creating or modifying
a script. Start with overview, then retrieve the relevant reference chapters.

Optional `topic: str` defaults to `"overview"` when omitted. Topic names are
case-sensitive: overview, language, lifecycle, market_data, trading, option_chain,
results, research_guidelines, examples. No other arguments are accepted.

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
