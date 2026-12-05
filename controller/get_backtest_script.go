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

type getBacktestScriptRequest struct {
	ID string `json:"id" jsonschema:"Backtest ID returned by submit_backtest"`
}

func registerGetBacktestScript(server *mcp.Server, repo *repository.Repository, userID int64, logger *slog.Logger) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_backtest_script",
		Description: "Retrieve the exact script saved with a backtest using its ID. Available for PENDING, COMPLETED, and FAILED backtests. Returns only id and script, scoped to the configured user. Does not execute, compile, modify, or resubmit the script and does not load results. Use this when inspecting or adapting a historical backtest's strategy.",
		InputSchema: map[string]any{
			"type":                 "object",
			"required":             []string{"id"},
			"properties":           map[string]any{"id": map[string]any{"type": "string", "minLength": 1}},
			"additionalProperties": false,
		},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input getBacktestScriptRequest) (*mcp.CallToolResult, any, error) {
		id, err := strconv.ParseInt(input.ID, 10, 64)
		if err != nil || id <= 0 {
			return nil, nil, fmt.Errorf("id must be a positive 64-bit integer string")
		}
		result, err := service.GetBacktestScript(ctx, repo, id, userID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil, fmt.Errorf("backtest not found")
		}
		if err != nil {
			logger.ErrorContext(ctx, "failed to retrieve backtest script", "backtest_id", id, "error", err)
			return nil, nil, fmt.Errorf("failed to retrieve backtest script")
		}
		return nil, result, nil
	})
}
