package controller

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"optionsbacktest/spec"
)

type getExamplesRequest struct {
	ID string `json:"id,omitempty"`
}

func registerGetExamples(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_examples",
		Description: "Omit id or pass an empty string to list strategy IDs as a JSON array. Pass one ID to read the complete commented Starlark script. No backtest is submitted.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"id": map[string]any{"type": "string", "description": "Case-sensitive example ID, e.g. nifty_monthly_short_strangle_45dte_to_21dte."},
			},
			"additionalProperties": false,
		},
	}, func(_ context.Context, _ *mcp.CallToolRequest, input getExamplesRequest) (*mcp.CallToolResult, any, error) {
		id := strings.TrimSpace(input.ID)
		var text string
		if id == "" {
			ids, err := spec.ExampleIDs()
			if err != nil {
				return nil, nil, err
			}
			data, err := json.Marshal(ids)
			if err != nil {
				return nil, nil, err
			}
			text = string(data)
		} else {
			script, err := spec.ExampleScript(id)
			if err != nil {
				return nil, nil, err
			}
			text = script
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
	})
}
