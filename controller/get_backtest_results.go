package controller

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strconv"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"optionsbacktest/repository"
	"optionsbacktest/service"
)

type getBacktestResultsRequest struct {
	ID string `json:"id" jsonschema:"Backtest ID returned by submit_backtest"`
}

func registerGetBacktestResults(server *mcp.Server, repo *repository.Repository, userID int64, logger *slog.Logger) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_backtest_results",
		Description: "Use after submit_backtest to retrieve status and results using the returned backtest ID. Results are not delivered through a callback; the client must request them with this tool. Returns PENDING while queued or executing, COMPLETED with the saved results, or FAILED with the execution error. If PENDING, call this tool again later with the same ID until COMPLETED or FAILED. New completed results contain only a simulations array, without a summary or top-level positions/trades arrays. Each simulation has an id, positions array, and aggregate pnl_history: arrays of [timestamp, realized_pnl, unrealized_pnl] in that exact order, summed across all its positions. Each position includes its own trades array in execution order and final realized_pnl/unrealized_pnl, but no pnl_history. Simulation IDs are not repeated on positions or trades. Timestamps are RFC3339 IST; P&L is in rupees. Read get_documentation(topic=\"results\") for history timing and field definitions. Older stored results may have a different format and are returned unchanged. Does not rerun the strategy or create another job.",
		InputSchema: map[string]any{
			"type":                 "object",
			"required":             []string{"id"},
			"properties":           map[string]any{"id": map[string]any{"type": "string", "minLength": 1}},
			"additionalProperties": false,
		},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input getBacktestResultsRequest) (*mcp.CallToolResult, any, error) {
		id, err := strconv.ParseInt(input.ID, 10, 64)
		if err != nil || id <= 0 {
			return nil, nil, fmt.Errorf("id must be a positive 64-bit integer string")
		}
		result, err := service.GetBacktestResults(ctx, repo, id, userID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil, fmt.Errorf("backtest not found")
		}
		if err != nil {
			logger.ErrorContext(ctx, "failed to retrieve backtest results", "backtest_id", id, "error", err)
			return nil, nil, fmt.Errorf("failed to retrieve backtest results")
		}
		return nil, result, nil
	})
}
