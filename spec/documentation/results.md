# Result records

Topic: `results`. This describes persisted output, not Starlark objects. Scripts
cannot access a results object or mutate these records. The MCP submission tool
returns an ID; get_backtest_results(id) returns status and the saved result when
complete. See [MCP tools](../mcp.md).

Successful worker output contains exactly two top-level arrays:

```json
{
  "positions": [],
  "trades": []
}
```

There is no summary. Existing database results from older runs are not rewritten;
they may lack pnl_history or contain fields from previous result formats.

## Position record

| Field | Type | Meaning |
|---|---|---|
| simulation_id | str | Simulation identifier within this backtest. |
| tradingsymbol | str | Exact underlying or option symbol. |
| quantity | int | Final signed option lots or underlying units, not turnover. |
| average_price | number | Weighted entry price in rupees; retained when closed. |
| realized_pnl | number | Cumulative realized rupee P&L across closes and reopens. |
| unrealized_pnl | number | Latest internal completed-candle mark in rupees; zero when closed. |
| pnl_history | array of arrays | Per-advance snapshots: [timestamp, realized_pnl, unrealized_pnl]. |

One record per traded symbol per simulation, including closed positions. Missing
completed candles can leave unrealized_pnl stale. There is no automatic liquidation
or assumed expiry settlement.

### P&L history array layout

```json
{
  "pnl_history": [
    ["2026-01-01T09:31:00+05:30", 0.00, 10.00],
    ["2026-01-01T09:32:00+05:30", 20.00, -5.00]
  ]
}
```

Each point has exactly three elements, in fixed order: RFC3339 IST timestamp,
cumulative realized rupee P&L, then unrealized rupee P&L. Points preserve advance
order. An empty history is [], not null. There are no per-point object keys.

Snapshots are recorded after accounting updates on every advance for existing
positions, before the strategy callback. Trades do not themselves append points;
their effect appears in the next advance. There are no points before a position
is created. The final 15:30 advance records a point without invoking the callback.
Closed positions record realized P&L and zero unrealized P&L. When completed
candles are missing, the retained unrealized mark is recorded rather than skipping
the snapshot. No aggregate portfolio curve is calculated.

## Trade record

`id: str`, `simulation_id: str`, `tradingsymbol: str`, `timestamp: str`,
`price: number`, `quantity: int`.

One record per successful place_trade call. There are no separate entry/exit
fields or side; signed quantity determines buy/sell. A partial close or reversal
still produces one trade record. Trades are sorted by timestamp within each
simulation, then simulations are concatenated in requested call order. This is
not necessarily globally chronological for overlapping/reordered ranges.

All output prices and P&L are rupee JSON numbers with paise precision. Timestamps
are RFC3339 in Asia/Kolkata. An empty successful backtest has positions=[] and
trades=[]. No totals are calculated in the result serializer.

On script/engine failure the worker saves {"error": "..."} and status FAILED,
not partial successful results. Submission itself does not validate the strategy.

[Position accounting](trading.md)
