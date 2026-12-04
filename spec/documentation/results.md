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

There is no summary or historical P&L series. Existing database results from older
runs are not rewritten and can still contain those former fields.

## Position record

| Field | Type | Meaning |
|---|---|---|
| simulation_id | str | Simulation identifier within this backtest. |
| tradingsymbol | str | Exact underlying or option symbol. |
| quantity | int | Final signed option lots or underlying units, not turnover. |
| average_price | number | Weighted entry price in rupees; retained when closed. |
| realized_pnl | number | Cumulative realized rupee P&L across closes and reopens. |
| unrealized_pnl | number | Latest internal completed-candle mark in rupees; zero when closed. |

One record per traded symbol per simulation, including closed positions. Missing
completed candles can leave unrealized_pnl stale. There is no automatic liquidation
or assumed expiry settlement. P&L histories are neither collected nor returned.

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
