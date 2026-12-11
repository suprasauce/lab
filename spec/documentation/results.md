# Result records

Topic: `results`. This describes persisted output, not Starlark objects. Scripts
cannot access a results object or mutate these records. The MCP submission tool
returns an ID; get_backtest_status(id) returns ID and status, plus the saved error
when FAILED and a nonempty message is available. After completion,
query_backtest_results(id, query) runs jq against the stored JSON and returns
only the query outputs. See [MCP tools](../mcp.md).

For guidance on analyzing and presenting results, read [Research guidelines](research_guidelines.md).

## Stored result structure

Successful worker output contains one top-level simulations array. Each simulation
contains positions; each position contains trades:

```json
{
  "simulations": [
    {
      "id": "1",
      "positions": [
        {
          "tradingsymbol": "NIFTY",
          "quantity": 0,
          "average_price": 100.0,
          "realized_pnl": 20.0,
          "unrealized_pnl": 0.0,
          "trades": [
            {
              "id": "1/1",
              "timestamp": "2026-01-01T09:30:00+05:30",
              "price": 100.0,
              "quantity": 1
            },
            {
              "id": "1/2",
              "timestamp": "2026-01-01T09:31:00+05:30",
              "price": 120.0,
              "quantity": -1
            }
          ],
          "pnl_history": [
            [
              "2026-01-01T09:31:00+05:30",
              0.0,
              10.0
            ],
            [
              "2026-01-01T09:32:00+05:30",
              20.0,
              0.0
            ]
          ]
        }
      ]
    }
  ]
}
```

History above is abbreviated. There is no summary or top-level positions/trades array.
Existing database results from older runs are not rewritten; they may have a
top-level trades array, simulation-level pnl_history, no history, or other previous-format fields.

## Simulation record: simulations[]

| Field | Type | Meaning |
|---|---|---|
| id | str | Simulation ID within this backtest: "1", "2", etc., in simulate call order. |
| positions | array of position records | Positions created in this simulation; [] if no trades occurred. |

Each ctx.simulate call produces one simulation entry, including ranges with no
session data or positions. Simulations preserve call order, even when their date
ranges overlap or are requested out of chronological order. A backtest with no
simulate calls returns {"simulations":[]}. IDs restart for each backtest.

## Position record: simulations[].positions[]

| Field | Type | Meaning |
|---|---|---|
| tradingsymbol | str | Exact underlying or option symbol. |
| quantity | int | Final signed option lots or underlying units, not turnover. |
| average_price | number | Weighted entry price in rupees; retained when closed. |
| realized_pnl | number | Cumulative realized rupee P&L across closes and reopens. |
| unrealized_pnl | number | Latest internal completed-candle mark in rupees; zero when closed. |
| trades | array of trade records | All executions belonging to this position; [] when empty. |
| pnl_history | array of arrays | Position snapshots: [timestamp, realized_pnl, unrealized_pnl]; [] when empty. |

One record per traded symbol per simulation, including closed positions. Missing
completed candles can leave unrealized_pnl stale. There is no automatic liquidation
or assumed expiry settlement. Use the parent simulation's id; it is not repeated
on positions or trades in result output. The Starlark position snapshot still
exposes simulation_id; see [trading](trading.md).

## Position P&L history: simulations[].positions[].pnl_history

```json
{
  "pnl_history": [
    ["2026-01-01T09:31:00+05:30", 0.00, 10.00],
    ["2026-01-01T09:32:00+05:30", 20.00, -5.00]
  ]
}
```

Each point has exactly three elements, in fixed order: RFC3339 IST timestamp,
this position's cumulative realized rupee P&L, then its unrealized rupee P&L.
Points preserve advance order. An empty history is [], not null. There are no
per-point object keys and no simulation-level history in new results.

During advance(), before the callback, each open position records one point after
its completed-candle mark is updated. No points exist before the position's first
trade. Missing completed candles retain the prior unrealized mark and still record
a point. Trades execute immediately but never append history themselves.

A full close is captured once at the next advance: cumulative realized P&L and
zero unrealized P&L, even if no option candle exists. Later advances skip that
closed position. Reopening the same symbol resumes the same history and cumulative
realized P&L, leaving a gap for its closed period. If a position opens and closes
within a single callback, the next advance still records its final point. Multiple
trades within one minute are represented by the next snapshot, not separate points.

The final 15:30 advance can record an open mark or pending final close without a
callback. Skipped trading days have no advances or points. An open position's
retained unrealized mark can be stale when completed candle data is missing.
History is not exposed to Starlark position snapshots. Independent positions and
simulations do not share history. Consumers aggregating sparse histories must
account for closed-period gaps and retained cumulative realized P&L.

## Nested trade record: simulations[].positions[].trades[]

`id: str`, `timestamp: str`,
`price: number`, `quantity: int`.

One record per successful place_trade call. There are no separate entry/exit
fields or side; signed quantity determines buy/sell. A partial close or reversal
still produces one trade record. Trades retain execution order within each
position, including order among trades with equal timestamps. Reopening a symbol
reuses its position, so the same nested array includes all its closes and reopens
within that simulation, not just a single round trip. The parent simulation supplies
the simulation ID, and the parent position supplies the trading symbol; neither
is repeated in each trade. Nested trades contain only id, timestamp, price, quantity.

Positions retain creation order within their simulation.
There is no globally sorted trade ledger; consumers needing one must flatten
simulations[].positions[].trades and order it as appropriate.

All output prices and P&L are rupee JSON numbers with paise precision. Timestamps
are RFC3339 in Asia/Kolkata. Empty simulations have positions=[].
No totals are calculated in the result serializer.

On script/engine failure the worker saves {"error": "..."} and status FAILED,
not partial successful results. Submission itself does not validate the strategy.

[Position accounting](trading.md)
