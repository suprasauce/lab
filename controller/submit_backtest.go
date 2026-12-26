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
	Script string `json:"script" jsonschema:"Complete Starlark strategy defining run(ctx) and passing a callback to simulate(start_date, end_date, on_candle)"`
}

type submitBacktestResponse struct {
	ID string `json:"id" jsonschema:"ID of the queued backtest"`
}

func registerSubmitBacktest(server *mcp.Server, repo *repository.Repository, pool *worker.WorkerPool, userID int64, logger *slog.Logger) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "submit_backtest",
		Description: "Queue a Starlark backtest using stored market data. Check get_available_instruments first. Submission returns an ID before the worker compiles and runs the script. Poll get_backtest_status with that ID while PENDING. Inspect the error on FAILED or use query_backtest_results on COMPLETED. Never resubmit to check progress.",
		InputSchema: map[string]any{
			"type":     "object",
			"required": []string{"script"},
			"properties": map[string]any{"script": map[string]any{
				"type": "string", "minLength": 1,
				"description": "Complete Starlark source defining run(ctx). Call simulate(start_date, end_date, on_candle=trade) with inclusive YYYY-MM-DD dates and a function trade(ctx) called once per one-minute tick.",
			}},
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
