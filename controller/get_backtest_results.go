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
		Description: "Retrieve a submitted backtest by ID. Returns PENDING while queued or executing, COMPLETED with the saved results, or FAILED with the execution error. Call again later if PENDING. Does not rerun the strategy.",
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
