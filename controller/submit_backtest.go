package controller

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"optionsbacktest/repository"
	"optionsbacktest/service"
	"optionsbacktest/worker"
)

type submitBacktestRequest struct {
	Script string `json:"script" jsonschema:"Complete Starlark strategy defining run(ctx) and passing a callback to ctx.simulate(start_date, end_date, on_candle)"`
}

type submitBacktestResponse struct {
	ID string `json:"id" jsonschema:"ID of the queued backtest"`
}

func registerSubmitBacktest(server *mcp.Server, repo *repository.Repository, pool *worker.WorkerPool, userID int64, logger *slog.Logger) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "submit_backtest",
		Description: "Submit a Starlark script for background backtesting. Returns its ID after saving and queuing the job, without waiting for execution. A successful submission does not mean the backtest completed. There is no callback or automatic result delivery. After submitting, you must call get_backtest_status with the returned ID. If PENDING, call get_backtest_status again later until COMPLETED or FAILED. After COMPLETED, use query_backtest_results to retrieve only the fields or calculations needed; do not resubmit the script to check progress.",
		InputSchema: map[string]any{
			"type":                 "object",
			"required":             []string{"script"},
			"properties":           map[string]any{"script": map[string]any{"type": "string", "minLength": 1}},
			"additionalProperties": false,
		},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input submitBacktestRequest) (*mcp.CallToolResult, submitBacktestResponse, error) {
		if strings.TrimSpace(input.Script) == "" {
			return nil, submitBacktestResponse{}, fmt.Errorf("script must not be empty")
		}
		id, err := service.SubmitBacktest(ctx, repo, pool, userID, input.Script)
		if err != nil {
			logger.ErrorContext(ctx, "failed to submit backtest", "error", err)
			return nil, submitBacktestResponse{}, fmt.Errorf("backtest submission failed")
		}
		return nil, submitBacktestResponse{ID: strconv.FormatInt(id, 10)}, nil
	})
}
