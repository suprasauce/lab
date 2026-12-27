# Lab Backtesting

A Go backtesting engine driven by Starlark scripts, with an independent Python
market-data fetcher. Both use the same PostgreSQL database.

## Architecture

```text
MCP submit_backtest(script) via /mcp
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

The Go server provides Starlark instructions during MCP initialization over
Streamable HTTP at `/mcp`. Call `get_examples()` for strategy IDs and
`get_examples(id="nifty_monthly_short_strangle_45dte_to_21dte")` for an annotated script. Add strategies as
`spec/examples/<id>.star` and rebuild the server to include them.
Use `get_available_instruments()` to check stored
data coverage before choosing dates. `submit_backtest` accepts only a non-empty
`script` string. The server inserts a
PENDING backtest, queues its ID, and returns `{"id":"123"}` without waiting for execution.
The worker loads and executes the stored script, then saves JSON results and marks
the record COMPLETED or FAILED. Poll `get_backtest_status(id)` while PENDING.
Use `get_backtest_script(id)` to retrieve the exact saved script for any backtest status.
After COMPLETED, use `query_backtest_results(id, query)` to retrieve selected
fields or calculations with jq instead of sending the entire results JSON.
For FAILED jobs the status tool includes the saved error when available.

The queue is in memory and starts empty. Two workers process submitted jobs
concurrently; completion order can differ from submission order. Startup does not
scan or recover PENDING backtests. There is no RUNNING status or automatic retry.

## Running the Go server

Set `DATABASE_URL` in the OS environment, then run:

```powershell
go run .
```

Connect an MCP client using Streamable HTTP to `http://localhost:8080/mcp`.
All submitted jobs belong to user ID `1`, which must exist in `lab.users`.
No user header or authentication is required.
See [the MCP contract](spec/mcp.md) for tool arguments and responses. The former
REST submission endpoint has been removed.

## Strategy execution

Scripts define `run(ctx)` and supply a callback to `simulate(start_date, end_date, on_candle)`. The entry point chooses
and runs inclusive date ranges. Each simulation has fresh positions, trades
and a market data cache. The script must clear `ctx.state` when independent runs are
required. Expiry discovery supports optional MONTHLY or WEEKLY filtering.

The engine advances in one-minute intervals on sessions with stored NIFTY data.
Callbacks run from 09:15 through 15:29 IST; 15:30 updates final completed-candle
P&L without another callback. Trades execute immediately at the script-supplied rupee price.

During a callback, `chart.get_candles(symbol, from_time, to_time, interval)`
returns a chronological list of candles. Both bounds are inclusive opening
times in IST (`YYYY-MM-DD HH:MM`). All arguments are required. The only
supported interval is `"1m"`. The earliest allowed start is midnight IST
29 calendar dates before today. The end cannot exceed the current tick.
History may precede the simulation. Missing minutes are skipped.

```python
now = ctx.tick_date + " " + ctx.tick_time
current = chart.get_candles("NIFTY", now, now, "1m")
session = chart.get_candles(symbol="NIFTY", from_time=ctx.tick_date + " 09:15",
                            to_time=now, interval="1m")
```

Equal bounds return one candle or `[]` if that minute is missing. Each candle
exposes its opening `date` (YYYY-MM-DD) and `time` (HH:MM) in IST, `volume` and
rupee prices `open`, `high`, `low` and `close`. Only the open is known at the
start of a minute. Use completed candles for indicators.

Chart reads, option selection spot prices and position marks share up to two 30-day windows per instrument
per simulation. The cache also remembers empty ranges.

Trades and positions use signed units. Option orders must be whole multiples
of the contract's lot size. To migrate a script that ordered options in lots,
use `quantity=lots * get_lot_size(symbol)` at entry. To close an entire
position, use `quantity=-position.quantity`. Scripts own entry,
exit, price selection, missing-data handling, and any intrabar ordering. Positions
are not automatically closed at session or simulation end.

Results contain simulations, each with an ID and positions. Each position includes
final realized/unrealized P&L, its trades, and one pnl_history array. It stores
[timestamp, realized_pnl, unrealized_pnl] in rupees only when either value changes during advance. Empty history means zero; values carry forward.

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
