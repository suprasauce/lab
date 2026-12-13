package controller

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"optionsbacktest/spec"
)

type getDocumentationRequest struct {
	Topic string `json:"topic,omitempty"`
}

func registerGetDocumentation(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_documentation",
		Description: "Read Lab's strategy programming documentation before creating or modifying a Starlark backtest script. Start with overview for the chapter index and reading order, then request the chapters relevant to the strategy. Covers language constraints, run/simulate callbacks, state, candle timing and look-ahead responsibility, trade sizing and pricing, positions, option selection, results, research guidelines, and working examples. Returns one chapter, not the entire guide.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"topic": map[string]any{
					"type":        "string",
					"description": "Chapter to retrieve; omit to read overview. Call the separate get_available_instruments tool for supported symbols and current stored historical ranges. Use research_guidelines for concise initial reporting and deeper exploration on request. Use results for position/trade fields and realized_pnl_history and unrealized_pnl_history array ordering, units, and snapshot timing.",
					"default":     "overview",
					"enum":        spec.DocumentationTopics(),
				},
			},
			"additionalProperties": false,
		},
	}, func(_ context.Context, _ *mcp.CallToolRequest, input getDocumentationRequest) (*mcp.CallToolResult, any, error) {
		content, err := spec.GetDocumentation(input.Topic)
		if err != nil {
			return nil, nil, err
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: content}}}, nil, nil
	})
}
