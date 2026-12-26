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

func registerQueryBacktestResults(server *mcp.Server, repo *repository.Repository, userID int64, logger *slog.Logger) {
	mcp.AddTool(server, &mcp.Tool{
		Name: "query_backtest_results",
		OutputSchema: map[string]any{
			"type": "object", "required": []string{"results"},
			"properties":           map[string]any{"results": map[string]any{"type": "array", "items": map[string]any{}}},
			"additionalProperties": false,
		},
		Description: `Run jq on a COMPLETED backtest's saved JSON. The root contains .simulations[] with id and positions[]. Each position has tradingsymbol, signed quantity, average_price, realized_pnl, unrealized_pnl, trades[] (id, timestamp, price, quantity) and pnl_history. Older formats can differ.
History rows are [timestamp, cumulative realized P&L, unrealized P&L] in rupees. Changes are sampled at the next clock advance. Start at zero and carry values forward. Add both components for total P&L at a point in time. Never sum cumulative snapshots across time.
Request only needed fields or aggregates. Keep initial reports concise. State the date range, open positions, whether totals include unrealized P&L and any material data gaps or fill assumptions.
Returns {results: [...]} with one entry per jq output, empty for no outputs. Limits: five seconds, 1000 outputs and 64 KiB. Over-limit queries fail without partial results. Read-only gojq with no external inputs, filesystem or environment access.`,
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
