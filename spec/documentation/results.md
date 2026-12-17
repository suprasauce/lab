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
          "pnl_history": [["2026-01-01T09:31:00+05:30", 0.00, 10.00], ["2026-01-01T09:32:00+05:30", 20.00, 0.00]]
        }
      ]
    }
  ]
}
```

The example shows a one-unit purchase and sale. There is no summary or top-level positions/trades array.
Existing database results from older runs are not rewritten; they may have a
top-level trades array, simulation-level pnl_history, no history, or other previous-format fields.

## Simulation record: simulations[]

| Field | Type | Meaning |
|---|---|---|
| id | str | Simulation ID within this backtest: "1", "2", etc., in simulate call order. |
| positions | array of position records | Positions created in this simulation; [] if no trades occurred. |

Each `simulate` call produces one simulation entry, including ranges with no
session data or positions. Simulations preserve call order, even when their date
ranges overlap or are requested out of chronological order. A backtest with no
simulate calls returns {"simulations":[]}. IDs restart for each backtest.

## Position record: simulations[].positions[]

| Field | Type | Meaning |
|---|---|---|
| tradingsymbol | str | Exact underlying or option symbol. |
| quantity | int | Final signed units for both options and underlyings. |
| average_price | number | Weighted entry price in rupees; retained when closed. |
| realized_pnl | number | Cumulative realized rupee P&L across closes and reopens. |
| unrealized_pnl | number | Latest internal completed-candle mark in rupees; zero when closed. |
| trades | array of trade records | All executions belonging to this position; [] when empty. |
| pnl_history | array of arrays | Change-only [timestamp, realized_pnl, unrealized_pnl] in rupees; [] means zero. |

One record per traded symbol per simulation, including closed positions. Missing
completed candles can leave unrealized_pnl stale. There is no automatic liquidation
or assumed expiry settlement. Use the parent simulation's id; it is not repeated
on positions or trades in result output. The Starlark position snapshot still
exposes simulation_id; see [trading](apis/trading.md).

## Position P&L history

Each position has one `pnl_history` array. Points are
`[timestamp, cumulative_realized_pnl, unrealized_pnl]`, with RFC3339 IST timestamps
and rupee amounts. Append only when either value changes at advance(). Empty
history means both values are zero; carry both values forward until the next point.
Initial [0,0] values are omitted; subsequent transitions back to zero are recorded.
No artificial final endpoint is appended.

History is sampled before the callback, after completed-candle marking. Missing
candles retain the previous mark and do not themselves create points. Trades
update accounting immediately but history only at the next advance; multiple
same-callback trades are sampled together. Closing sets unrealized to zero;
reopening reuses the same position and history. The final 15:30 advance follows
the same rule. History is not exposed to scripts. Add the two P&L values for total
P&L at each point. Existing saved backtests are not migrated.

## Nested trade record: simulations[].positions[].trades[]

`id: str`, `timestamp: str`,
`price: number`, `quantity: int`.

Position and trade quantities use signed units. Older saved results may still
express option quantities in lots. The engine leaves those results unchanged.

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

## Query a completed backtest

Pass the following jq expression as `query` to `query_backtest_results` with
the completed backtest's ID. It produces one row per simulation, including
those with no trades.

```jq
.simulations[] | {
  id,
  trades: ([.positions[] | .trades | length] | add // 0),
  final_pnl: ([.positions[] | .realized_pnl + .unrealized_pnl] | add // 0)
}
```

For the sample above, the tool returns `{"results":[{"id":"1","trades":2,"final_pnl":20}]}`.
Summing all history points would count earlier cumulative values repeatedly.
To reconstruct a portfolio path, merge timestamps, carry each position's latest
values forward from zero and sum across positions at each timestamp. Keep
overlapping simulations separate unless the strategy defines how to combine them.

[Position accounting](apis/trading.md) · [All topics](overview.md)
