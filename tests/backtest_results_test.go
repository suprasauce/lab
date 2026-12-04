package tests

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"optionsbacktest/repository"
)

func TestGetBacktestResultsStatuses(t *testing.T) {
	for _, tt := range []struct {
		name, status string
		stored       any
		want         string
	}{
		{"pending", "PENDING", nil, `{"id":"123","status":"PENDING"}`},
		{"simulation history preserved", "COMPLETED", `{"simulations":[{"id":"1","pnl_history":[["2026-01-01T09:32:00+05:30",20.00,-5.00]],"positions":[{"realized_pnl":20.00,"unrealized_pnl":-5.00,"trades":[]}]}]}`, `{"id":"123","status":"COMPLETED","results":{"simulations":[{"id":"1","pnl_history":[["2026-01-01T09:32:00+05:30",20.00,-5.00]],"positions":[{"realized_pnl":20.00,"unrealized_pnl":-5.00,"trades":[]}]}]}}`},
		{"grouped simulations", "COMPLETED", `{"simulations":[{"id":"1","positions":[{"realized_pnl":20.00,"unrealized_pnl":0.00,"pnl_history":[["2026-01-01T09:32:00+05:30",20.00,0.00]],"trades":[{"id":"1/1","quantity":1,"price":100.00}]}]},{"id":"2","positions":[]}]}`, `{"id":"123","status":"COMPLETED","results":{"simulations":[{"id":"1","positions":[{"realized_pnl":20.00,"unrealized_pnl":0.00,"pnl_history":[["2026-01-01T09:32:00+05:30",20.00,0.00]],"trades":[{"id":"1/1","quantity":1,"price":100.00}]}]},{"id":"2","positions":[]}]}}`},
		{"completed", "COMPLETED", `{"positions":[{"realized_pnl":123.45,"unrealized_pnl":-12.34,"trades":[{"quantity":-1,"price":150.50}]}]}`, `{"id":"123","status":"COMPLETED","results":{"positions":[{"realized_pnl":123.45,"unrealized_pnl":-12.34,"trades":[{"quantity":-1,"price":150.50}]}]}}`},
		{"empty results", "COMPLETED", `{"positions":[]}`, `{"id":"123","status":"COMPLETED","results":{"positions":[]}}`},
		{"history arrays preserved", "COMPLETED", `{"positions":[{"realized_pnl":20.00,"unrealized_pnl":-5.00,"pnl_history":[["2026-01-01T09:31:00+05:30",0.00,10.00],["2026-01-01T09:32:00+05:30",20.00,-5.00]],"trades":[]}]}`, `{"id":"123","status":"COMPLETED","results":{"positions":[{"realized_pnl":20.00,"unrealized_pnl":-5.00,"pnl_history":[["2026-01-01T09:31:00+05:30",0.00,10.00],["2026-01-01T09:32:00+05:30",20.00,-5.00]],"trades":[]}]}}`},
		{"legacy results preserved", "COMPLETED", `{"summary":{"total_pnl":1.23},"positions":[],"trades":[]}`, `{"id":"123","status":"COMPLETED","results":{"summary":{"total_pnl":1.23},"positions":[],"trades":[]}}`},
		{"failed", "FAILED", `{"error":"Missing option chain data"}`, `{"id":"123","status":"FAILED","error":"Missing option chain data"}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, session, mock, _, _ := setupMCP(t)
			// The query must use the configured user's ID (2 in this isolated fixture).
			mock.ExpectQuery(repository.QueryGetBacktestResults).WithArgs(int64(123), int64(2)).
				WillReturnRows(sqlmock.NewRows([]string{"id", "status", "results"}).AddRow(int64(123), tt.status, tt.stored)).RowsWillBeClosed()
			result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "get_backtest_results", Arguments: map[string]any{"id": "123"}})
			if err != nil {
				t.Fatal(err)
			}
			if result.IsError {
				t.Fatalf("unexpected tool error: %+v", result)
			}
			got, err := json.Marshal(result.StructuredContent)
			if err != nil {
				t.Fatal(err)
			}
			decode := func(raw []byte) any {
				t.Helper()
				var value any
				decoder := json.NewDecoder(bytes.NewReader(raw))
				decoder.UseNumber()
				if err := decoder.Decode(&value); err != nil {
					t.Fatal(err)
				}
				return value
			}
			if !reflect.DeepEqual(decode(got), decode([]byte(tt.want))) {
				t.Fatalf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestGetBacktestResultsRejectsInvalidIDs(t *testing.T) {
	for name, arguments := range map[string]map[string]any{
		"missing": {}, "empty": {"id": ""}, "zero": {"id": "0"},
		"negative": {"id": "-1"}, "text": {"id": "bt_123"},
		"overflow": {"id": "9223372036854775808"}, "number": {"id": 123},
		"extra argument": {"id": "123", "user_id": 1},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, session, _, _, _ := setupMCP(t)
			result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "get_backtest_results", Arguments: arguments})
			if err == nil && !result.IsError {
				t.Fatalf("invalid arguments accepted: %v", arguments)
			}
		})
	}
}

func TestGetBacktestResultsFailures(t *testing.T) {
	for _, tt := range []struct {
		name, status string
		stored       any
		dbError      error
		want         string
	}{
		{name: "missing or another user", dbError: sql.ErrNoRows, want: "backtest not found"},
		{name: "database error", dbError: errors.New("private database detail"), want: "failed to retrieve backtest results"},
		{name: "completed without results", status: "COMPLETED", want: "failed to retrieve backtest results"},
		{name: "completed null results", status: "COMPLETED", stored: "null", want: "failed to retrieve backtest results"},
		{name: "failure without error", status: "FAILED", stored: "{}", want: "failed to retrieve backtest results"},
		{name: "unexpected status", status: "UNKNOWN", want: "failed to retrieve backtest results"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, session, mock, _, _ := setupMCP(t)
			expect := mock.ExpectQuery(repository.QueryGetBacktestResults).WithArgs(int64(123), int64(2))
			if tt.dbError != nil {
				expect.WillReturnError(tt.dbError)
			} else {
				expect.WillReturnRows(sqlmock.NewRows([]string{"id", "status", "results"}).AddRow(int64(123), tt.status, tt.stored))
			}
			result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "get_backtest_results", Arguments: map[string]any{"id": "123"}})
			if err != nil {
				t.Fatal(err)
			}
			if !result.IsError || len(result.Content) != 1 {
				t.Fatalf("expected tool error: %+v", result)
			}
			message := result.Content[0].(*mcp.TextContent).Text
			if message != tt.want || strings.Contains(message, "private database detail") {
				t.Fatalf("unexpected error: %s", message)
			}
		})
	}
}
