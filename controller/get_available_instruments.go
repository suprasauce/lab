package controller

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"optionsbacktest/repository"
	"optionsbacktest/service"
)

func registerGetAvailableInstruments(server *mcp.Server, repo *repository.Repository, logger *slog.Logger) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_available_instruments",
		Description: "List instruments with stored underlying candles and current PostgreSQL coverage before choosing backtest dates. Returns instruments with symbol, available_from/to (underlying 1-minute candle dates in IST), and options grouped by type MONTHLY or WEEKLY with available_from/to representing fetched expiry dates. Ranges do not guarantee uninterrupted candles or data for every contract. No external ingestion. Instruments without underlying candles are excluded; date ranges are non-null. Options is empty when no expiries are marked fetched. No arguments.",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		result, err := service.GetAvailableInstruments(ctx, repo)
		if err != nil {
			logger.ErrorContext(ctx, "failed to retrieve available instruments", "error", err)
			return nil, nil, fmt.Errorf("failed to retrieve available instruments")
		}
		return nil, result, nil
	})
}
