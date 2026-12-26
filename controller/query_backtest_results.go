package controller

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"optionsbacktest/repository"
	"optionsbacktest/service"
)

type queryBacktestResultsRequest struct {
	ID    string `json:"id"`
	Query string `json:"query"`
}

type queryBacktestResultsResponse struct {
	Results json.RawMessage `json:"results"`
}

const queryBacktestResultsDescription = `Query a COMPLETED backtest with a read-only jq expression. The query runs directly on the saved JSON. Start at .simulations. The results array wraps the tool response only.

Example saved result (illustrative values, current format):
{
  "simulations": [
    {
      "id": "1",
      "positions": [
        {
          "tradingsymbol": "NIFTY",
          "quantity": 0,
          "average_price": 25000.00,
          "realized_pnl": 50.00,
          "unrealized_pnl": 0.00,
          "pnl_history": [
            ["2026-01-05T09:31:00+05:30", 0.00, 10.00],
            ["2026-01-05T09:32:00+05:30", 0.00, -20.00],
            ["2026-01-05T09:33:00+05:30", 50.00, 0.00]
          ],
          "trades": [
            {"id": "1/1", "timestamp": "2026-01-05T09:30:00+05:30", "price": 25000.00, "quantity": 1},
            {"id": "1/2", "timestamp": "2026-01-05T09:32:00+05:30", "price": 25050.00, "quantity": -1}
          ]
        }
      ]
    }
  ]
}

All prices and P&L are in INR. Timestamps use RFC3339 in IST (+05:30). Quantities are signed units and already include lot size. Older saved formats may differ.

Backtest and simulation fields
- simulations: one independent record per simulate() call, in execution order.
- id: simulation ID string within this backtest.
- positions: one record per traded symbol, including closed positions. Empty if no trades occurred.

Position fields
- tradingsymbol: instrument symbol.
- quantity: final net units. Positive is long, negative is short, zero is closed.
- average_price: weighted average entry price per unit, retained after closing.
- realized_pnl: cumulative P&L from closed units, including partial exits and earlier closes of the same symbol in this simulation.
- unrealized_pnl: final P&L on open units. Lab marks positions using completed candle closes and retains the previous mark when a candle is missing. Closed positions have zero unrealized P&L.
- pnl_history: chronological snapshots of changes in this position's P&L.
- trades: individual executions for this position, including entries and exits.

Trade fields
- id: unique within the backtest, formatted as <simulation_id>/<trade_sequence>.
- timestamp: execution time.
- price: execution price per unit.
- quantity: units bought (positive) or sold (negative) in this execution.

Reading pnl_history
Each row is [timestamp, cumulative realized P&L, unrealized P&L] at indices 0, 1 and 2. Lab records a row only when either value changes. Trades in a tick are reflected together at the next clock advance. In the example, the 09:32 sale appears in the 09:33 snapshot.
Start each position at zero, including empty histories. Carry the last values forward between changes. Add [1] and [2] for total P&L at a point in time. Never sum snapshots across time or multiply P&L by lot size.
For a simulation equity curve, align all position histories on the union of timestamps, forward-fill each position independently, then sum across positions. Calculate simulation drawdown from that combined curve.

Example jq queries
Final P&L including unrealized P&L across all simulations (only when combining runs makes sense):
[.simulations[].positions[] | .realized_pnl + .unrealized_pnl] | add // 0

Final P&L by simulation:
.simulations[] | {id, pnl: ([.positions[] | .realized_pnl + .unrealized_pnl] | add // 0)}

Number of executions across all simulations:
[.simulations[].positions[] | (.trades | length)] | add // 0

Maximum drawdown in INR per position, measured from an initial P&L of zero:
.simulations[] | .id as $sim | .positions[] | {simulation: $sim, tradingsymbol, max_drawdown: (reduce .pnl_history[] as $row ({peak: 0, dd: 0}; ($row[1] + $row[2]) as $pnl | .peak = ([.peak, $pnl] | max) | .dd = ([.dd, .peak - $pnl] | max)) | .dd)}

Filter and aggregate in jq. Request only the fields needed. Keep initial reports concise. State the date range when known, open positions, whether totals include unrealized P&L and any material data gaps or fill assumptions.

The response key results contains one array element per jq output. For the first query above, the example returns {"results":[50]}. No outputs produce {"results":[]}. A query emitting one array produces a nested array.
Read-only gojq has no external inputs, filesystem or environment access. Limits are five seconds, 1000 emitted values and 64 KiB of encoded output. Over-limit queries fail without partial results.`

func registerQueryBacktestResults(server *mcp.Server, repo *repository.Repository, userID int64, logger *slog.Logger) {
	mcp.AddTool(server, &mcp.Tool{
		Name: "query_backtest_results",
		OutputSchema: map[string]any{
			"type": "object", "required": []string{"results"},
			"properties":           map[string]any{"results": map[string]any{"type": "array", "items": map[string]any{}}},
			"additionalProperties": false,
		},
		Description: queryBacktestResultsDescription,
		InputSchema: map[string]any{
			"type": "object", "required": []string{"id", "query"},
			"properties": map[string]any{
				"id":    map[string]any{"type": "string", "minLength": 1, "description": "Completed backtest ID returned by submit_backtest."},
				"query": map[string]any{"type": "string", "minLength": 1, "description": "jq expression on the saved result, e.g. .simulations[] | {id, position_count: (.positions | length)}"},
			},
			"additionalProperties": false,
		},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input queryBacktestResultsRequest) (*mcp.CallToolResult, queryBacktestResultsResponse, error) {
		id, err := strconv.ParseInt(input.ID, 10, 64)
		if err != nil || id <= 0 {
			return nil, queryBacktestResultsResponse{}, fmt.Errorf("id must be a positive 64-bit integer string")
		}
		if strings.TrimSpace(input.Query) == "" {
			return nil, queryBacktestResultsResponse{}, fmt.Errorf("query must not be empty")
		}
		result, err := service.QueryBacktestResults(ctx, repo, id, userID, input.Query)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, queryBacktestResultsResponse{}, fmt.Errorf("backtest not found")
		}
		if err != nil {
			logger.ErrorContext(ctx, "failed to query backtest results", "backtest_id", id, "error", err)
			return nil, queryBacktestResultsResponse{}, err
		}
		return nil, queryBacktestResultsResponse{Results: result}, nil
	})
}
