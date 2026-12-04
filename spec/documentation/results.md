# Result records

Topic: `results`. This describes persisted output, not Starlark objects. Scripts
cannot access a results object or mutate these records. The MCP submission tool
returns an ID; get_backtest_results(id) returns status and the saved result when
complete. See [MCP tools](../mcp.md).

Successful worker output contains one top-level simulations array. Each simulation
contains positions; each position contains trades:

```json
{
    "simulations":  [
                        {
                            "id":  "1",
                            "positions":  [
                                              {
                                                  "tradingsymbol":  "NIFTY",
                                                  "quantity":  0,
                                                  "average_price":  100.00,
                                                  "realized_pnl":  20.00,
                                                  "unrealized_pnl":  0.00,
                                                  "trades":  [
                                                                 {
                                                                     "id":  "1/1",
                                                                     "timestamp":  "2026-01-01T09:30:00+05:30",
                                                                     "price":  100.00,
                                                                     "quantity":  1
                                                                 },
                                                                 {
                                                                     "id":  "1/2",
                                                                     "timestamp":  "2026-01-01T09:31:00+05:30",
                                                                     "price":  120.00,
                                                                     "quantity":  -1
                                                                 }
                                                             ]
                                              }
                                          ],
                            "pnl_history":  [
                                                [
                                                    "2026-01-01T09:31:00+05:30",
                                                    0.00,
                                                    10.00
                                                ],
                                                [
                                                    "2026-01-01T09:32:00+05:30",
                                                    20.00,
                                                    0.00
                                                ]
                                            ]
                        }
                    ]
}
```

History above is abbreviated. There is no summary or top-level positions/trades array.
Existing database results from older runs are not rewritten; they may have a
top-level trades array, lack pnl_history, or contain other previous-format fields.

## Simulation record: simulations[]

| Field | Type | Meaning |
|---|---|---|
| id | str | Simulation ID within this backtest: "1", "2", etc., in simulate call order. |
| pnl_history | array of arrays | Aggregate simulation P&L per advance: [timestamp, realized_pnl, unrealized_pnl]. |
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

One record per traded symbol per simulation, including closed positions. Missing
completed candles can leave unrealized_pnl stale. There is no automatic liquidation
or assumed expiry settlement. Use the parent simulation's id; it is not repeated
on positions or trades in result output. The Starlark position snapshot still
exposes simulation_id; see [trading](trading.md).

## Simulation P&L history: simulations[].pnl_history

```json
{
  "pnl_history": [
    ["2026-01-01T09:31:00+05:30", 0.00, 10.00],
    ["2026-01-01T09:32:00+05:30", 20.00, -5.00]
  ]
}
```

Each point has exactly three elements, in fixed order: RFC3339 IST timestamp,
cumulative realized rupee P&L summed across all positions, then their combined
unrealized rupee P&L. Points preserve advance
order. An empty history is [], not null. There are no per-point object keys.

One simulation-wide snapshot is recorded after updating all positions on each
advance, before the strategy callback. No per-position history is stored or returned.
Trades do not append points; their effect appears in the next advance. Before any
positions exist, advances record zeros. A full session has 376 points from 09:15
through 15:30 inclusive; skipped days have none. The final 15:30 advance records a
point without invoking the callback. Closed positions still contribute cumulative
realized P&L and zero unrealized P&L. Missing completed candles retain the affected
position's prior unrealized mark; the aggregate point is still recorded.
Simulations have independent histories; there is no cross-simulation aggregate.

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
