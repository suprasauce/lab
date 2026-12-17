package tests

import (
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"optionsbacktest/spec"
)

func TestGetDocumentationTopics(t *testing.T) {
	wantTopics := strings.Fields("chart context date examples option_chain overview research_guidelines results scripting simulation starlark trading")
	if got := spec.DocumentationTopics(); !slices.Equal(got, wantTopics) {
		t.Fatalf("documentation topics = %v, want %v", got, wantTopics)
	}
	for _, topic := range wantTopics {
		t.Run(topic, func(t *testing.T) {
			ctx, session, _, _, _ := setupMCP(t)
			result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "get_documentation", Arguments: map[string]any{"topic": topic}})
			if err != nil {
				t.Fatal(err)
			}
			if result.IsError || len(result.Content) != 1 || result.StructuredContent != nil {
				t.Fatalf("expected a single text chapter: %+v", result)
			}
			content, ok := result.Content[0].(*mcp.TextContent)
			if !ok {
				t.Fatalf("expected text, got %T", result.Content[0])
			}
			want, err := spec.GetDocumentation(topic)
			if err != nil {
				t.Fatal(err)
			}
			if content.Text != want || strings.TrimSpace(want) == "" {
				t.Fatal("tool did not return exactly the requested chapter")
			}
		})
	}
}

func TestGetDocumentationDefaultsToOverview(t *testing.T) {
	ctx, session, _, _, _ := setupMCP(t)
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "get_documentation"})
	if err != nil {
		t.Fatal(err)
	}
	want, err := spec.GetDocumentation("overview")
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError || len(result.Content) != 1 || result.Content[0].(*mcp.TextContent).Text != want {
		t.Fatalf("expected overview: %+v", result)
	}
}

func TestGetDocumentationRejectsInvalidArguments(t *testing.T) {
	for name, arguments := range map[string]map[string]any{
		"unknown topic":   {"topic": "unknown"},
		"old language":    {"topic": "language"},
		"old lifecycle":   {"topic": "lifecycle"},
		"old market data": {"topic": "market_data"},
		"internal report": {"topic": "validation"},
		"path traversal":  {"topic": "../../README"},
		"wrong type":      {"topic": 123},
		"extra argument":  {"topic": "overview", "path": "README.md"},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, session, _, _, _ := setupMCP(t)
			result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "get_documentation", Arguments: arguments})
			if err == nil && !result.IsError {
				t.Fatal("invalid arguments accepted")
			}
			if name == "unknown topic" {
				message := ""
				if err != nil {
					message = err.Error()
				} else {
					message = result.Content[0].(*mcp.TextContent).Text
				}
				for _, topic := range spec.DocumentationTopics() {
					if !strings.Contains(message, topic) {
						t.Fatalf("error did not list valid topic %q: %s", topic, message)
					}
				}
			}
		})
	}
}

func TestDocumentationDoesNotDependOnWorkingDirectory(t *testing.T) {
	want, err := spec.GetDocumentation("trading")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	got, err := spec.GetDocumentation("trading")
	if err != nil || got != want {
		t.Fatalf("embedded documentation changed outside the repository: %v", err)
	}
}
