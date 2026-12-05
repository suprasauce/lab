package tests

import (
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"optionsbacktest/repository"
)

func TestGetBacktestScriptReturnsExactSavedSource(t *testing.T) {
	for _, script := range []string{"", "not valid Starlark!", "# saved source\n\ndef run(ctx):\n\tctx.state[\"name\"] = \"NIFTY ₹\"\n"} {
		t.Run(script, func(t *testing.T) {
			ctx, session, mock, _, _ := setupMCP(t)
			// Select only saved source and enforce user ownership, without reading results/status.
			mock.ExpectQuery(repository.QueryGetBacktestScript).WithArgs(int64(123), int64(2)).
				WillReturnRows(sqlmock.NewRows([]string{"id", "script"}).AddRow(123, script)).RowsWillBeClosed()
			result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "get_backtest_script", Arguments: map[string]any{"id": "123"}})
			if err != nil || result.IsError {
				t.Fatalf("%v, %+v", err, result)
			}
			output := result.StructuredContent.(map[string]any)
			if len(output) != 2 || output["id"] != "123" || output["script"] != script {
				t.Fatalf("unexpected saved script: %#v", output)
			}
		})
	}
}

func TestGetBacktestScriptFailures(t *testing.T) {
	for _, tt := range []struct {
		name    string
		failure error
		want    string
	}{
		{"missing or another user", sql.ErrNoRows, "backtest not found"},
		{"database error", errors.New("private database detail"), "failed to retrieve backtest script"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, session, mock, _, _ := setupMCP(t)
			mock.ExpectQuery(repository.QueryGetBacktestScript).WithArgs(int64(123), int64(2)).WillReturnError(tt.failure)
			result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "get_backtest_script", Arguments: map[string]any{"id": "123"}})
			if err != nil || !result.IsError || len(result.Content) != 1 {
				t.Fatalf("%v, %+v", err, result)
			}
			if text := result.Content[0].(*mcp.TextContent).Text; text != tt.want {
				t.Fatalf("error = %q; want %q", text, tt.want)
			}
		})
	}
}
