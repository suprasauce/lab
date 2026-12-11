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

type getBacktestStatusRequest struct {
	ID string `json:"id" jsonschema:"Backtest ID returned by submit_backtest"`
}

func registerGetBacktestStatus(server *mcp.Server, repo *repository.Repository, userID int64, logger *slog.Logger) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_backtest_status",
		Description: "Get the id and status of a submitted backtest: PENDING, COMPLETED, or FAILED. FAILED includes the saved execution error when available. Poll again later while PENDING. Use query_backtest_results after COMPLETED to query saved results. Does not execute or resubmit the job.",
		InputSchema: map[string]any{
			"type":                 "object",
			"required":             []string{"id"},
			"properties":           map[string]any{"id": map[string]any{"type": "string", "minLength": 1}},
			"additionalProperties": false,
		},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input getBacktestStatusRequest) (*mcp.CallToolResult, any, error) {
		id, err := strconv.ParseInt(input.ID, 10, 64)
		if err != nil || id <= 0 {
			return nil, nil, fmt.Errorf("id must be a positive 64-bit integer string")
		}
		result, err := service.GetBacktestStatus(ctx, repo, id, userID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil, fmt.Errorf("backtest not found")
		}
		if err != nil {
			logger.ErrorContext(ctx, "failed to retrieve backtest status", "backtest_id", id, "error", err)
			return nil, nil, fmt.Errorf("failed to retrieve backtest status")
		}
		return nil, result, nil
	})
}
