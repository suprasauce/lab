# Lab Backtesting

A Go backtesting engine driven by Starlark scripts, with an independent Python
market-data fetcher. Both use the same PostgreSQL database.

## Architecture

```text
POST /api/backtests
        |
Controller -> Service -> Repository -> PostgreSQL
                  |
            In-memory queue
                  |
           Background worker
                  |
         Starlark + Go engine
                  |
      Results saved to PostgreSQL
```

The Go server exposes only `POST /api/backtests`. A request supplies a script and
a positive numeric `X-User-ID` for an existing user in `lab.users`. The server
inserts a PENDING backtest, queues its ID, and returns `202 Accepted` with the ID.
The worker loads and executes the stored script, then saves JSON results and marks
the record COMPLETED or FAILED. There are no backtest read endpoints in this
server; results remain available in `lab.backtests`.

The queue is in memory. On startup the worker reloads PENDING backtests from
PostgreSQL, oldest first. Interrupted jobs restart from the beginning. There is
one worker and no RUNNING status or automatic retry during normal operation.

## Running the Go server

Set `DATABASE_URL` in the OS environment, then run:

```powershell
go run .
```

The server listens on port 8080. See [the API specification](spec/openapi.yaml)
for the submission request and response. User identification uses `X-User-ID`;
authentication is not implemented.

## Strategy execution

Scripts define `initialize(ctx)` and `on_candle(ctx)`. Initialization configures
and runs inclusive date ranges. Each simulation has fresh positions, trades,
and indicator state; the script must clear `ctx.state` when independent runs are
required. Expiry discovery supports optional MONTHLY or WEEKLY filtering.

The engine advances in one-minute intervals on sessions with stored NIFTY data.
Callbacks run from 09:15 through 15:29 IST; 15:30 updates final completed-candle
P&L without another callback. The current minute's full OHLC is available to the
script. Trades execute immediately at the script-supplied rupee price.

Option quantities are signed lots; underlying quantities are signed units.
The engine applies option lot sizes when calculating P&L. Scripts own entry,
exit, price selection, missing-data handling, and any intrabar ordering. Positions
are not automatically closed at session or simulation end.

Results contain a summary, positions with P&L histories, and individual trades.
See [the Starlark API reference](spec/starlark-api.md) for functions, semantics,
and complete strategy examples.

## Market data

`data-fetcher/` is independent of the Go module. It ingests one-minute underlying
candles and historical option chains into PostgreSQL using its configured provider.
Underlying ingestion is manual. An option chain is marked available only after
its ingestion commits. Go reads stored data and never starts external ingestion.

See [the data-fetcher README](data-fetcher/README.md) for dependencies,
configuration, and API examples. Both services must use the same database.

## Verification

```powershell
go test ./...
```
