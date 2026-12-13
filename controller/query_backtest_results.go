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
		Description: "Run a jq expression against a COMPLETED backtest's saved results JSON. The query root is the stored results object, not an id/status wrapper. Returns {results: [...]} containing every value emitted by jq; no outputs means an empty array. Use projections, filters, and reductions to retrieve only needed data or calculate statistics. Keep initial analysis concise and suggest deeper exploration rather than automatically performing it; read get_documentation(topic=\"research_guidelines\") for research guidelines. New results store separate realized_pnl_history and unrealized_pnl_history on each position: [timestamp, value] in rupees, sampled at advance only when changed. Empty means zero; carry values forward and merge timestamps to calculate total P&L. Older stored formats are unchanged. Read get_documentation(topic=\"results\") for the data structure. Example query: .simulations[] | {id, position_count: (.positions | length)}. Uses gojq; five-second execution timeout, maximum 1000 output values and 64 KiB encoded output. Over-limit queries fail without partial results. Does not modify results or rerun a backtest. No filesystem, environment, or external input access is configured.",
		InputSchema: map[string]any{
			"type": "object", "required": []string{"id", "query"},
			"properties":           map[string]any{"id": map[string]any{"type": "string", "minLength": 1}, "query": map[string]any{"type": "string", "minLength": 1}},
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
