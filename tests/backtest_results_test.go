package tests

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"optionsbacktest/repository"
	"optionsbacktest/service"
)

func TestGetBacktestStatus(t *testing.T) {
	for _, tt := range []struct{ status, savedError string }{
		{"PENDING", ""}, {"COMPLETED", ""},
		{"FAILED", "option chain not available for NIFTY expiry 2026-12-15"},
		{"FAILED", ""},
	} {
		t.Run(tt.status+tt.savedError, func(t *testing.T) {
			ctx, session, mock, _, _ := setupMCP(t)
			mock.ExpectQuery(repository.QueryGetBacktestStatus).WithArgs(int64(123), int64(2)).WillReturnRows(sqlmock.NewRows([]string{"id", "status", "error"}).AddRow(123, tt.status, tt.savedError))
			result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "get_backtest_status", Arguments: map[string]any{"id": "123"}})
			if err != nil || result.IsError {
				t.Fatalf("%v, %+v", err, result)
			}
			output := result.StructuredContent.(map[string]any)
			fields := 2
			if tt.savedError != "" {
				fields++
				if output["error"] != tt.savedError {
					t.Fatalf("saved failure message not returned: %v", output)
				}
			}
			if len(output) != fields || output["id"] != "123" || output["status"] != tt.status {
				t.Fatalf("unexpected status: %v", output)
			}
		})
	}
}

func TestBacktestToolsInvalidArguments(t *testing.T) {
	for _, name := range []string{"get_backtest_status", "query_backtest_results", "get_backtest_script"} {
		for _, args := range []map[string]any{{}, {"id": "0"}, {"id": "-1"}, {"id": 123}, {"id": "9223372036854775808"}, {"id": "123", "user_id": 1}} {
			t.Run(name, func(t *testing.T) {
				ctx, session, _, _, _ := setupMCP(t)
				result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
				if err == nil && !result.IsError {
					t.Fatal("invalid args accepted")
				}
			})
		}
	}
	for _, query := range []any{"", "  ", 123} {
		t.Run("invalid query", func(t *testing.T) {
			ctx, session, _, _, _ := setupMCP(t)
			result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "query_backtest_results", Arguments: map[string]any{"id": "123", "query": query}})
			if err == nil && !result.IsError {
				t.Fatal("invalid query accepted")
			}
		})
	}
}

func TestQueryBacktestResults(t *testing.T) {
	stored := `{"simulations":[{"id":"1","positions":[{"pnl_history":[["a",0,10],["b",0,-20],["c",5,0]]}]}]}`
	for _, tt := range []struct {
		name, query, want, status string
		stored                    any
		dbErr                     error
		wantErr                   string
	}{
		{name: "projection", query: `.simulations[] | {id, count: (.positions|length)}`, want: `[{"id":"1","count":1}]`},
		{name: "drawdown reduction", query: `.simulations[].positions[] | reduce .pnl_history[] as $p ({peak:0, drawdown:0}; ($p[1]+$p[2]) as $v | .peak = ([.peak,$v]|max) | .drawdown = ([.drawdown, (.peak-$v)]|max)) | .drawdown`, want: `[30]`},
		{name: "multiple outputs", query: `.simulations[].positions[].pnl_history[][2]`, want: `[10,-20,0]`},
		{name: "no outputs", query: `empty`, want: `[]`},
		{name: "null output", query: `null`, want: `[null]`},
		{name: "legacy", query: `.error`, stored: `{"error":"saved failure"}`, want: `["saved failure"]`},
		{name: "pending", query: `.`, status: "PENDING", wantErr: "require COMPLETED"},
		{name: "failed", query: `.`, status: "FAILED", wantErr: "require COMPLETED"},
		{name: "missing results", query: `.`, stored: "null", wantErr: "missing or invalid"},
		{name: "missing backtest", query: `.`, dbErr: sql.ErrNoRows, wantErr: "backtest not found"},
		{name: "database error", query: `.`, dbErr: errors.New("private database detail"), wantErr: "failed to retrieve backtest results"},
		{name: "runtime error", query: `error("bad query")`, wantErr: "bad query"},
		{name: "output count", query: `range(1001)`, wantErr: "exceeds limits"},
		{name: "output bytes", query: `"x" * 65536`, wantErr: "exceeds limits"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, session, mock, _, _ := setupMCP(t)
			exp := mock.ExpectQuery(repository.QueryGetBacktestResults).WithArgs(int64(123), int64(2))
			if tt.dbErr != nil {
				exp.WillReturnError(tt.dbErr)
			} else {
				status := tt.status
				if status == "" {
					status = "COMPLETED"
				}
				data := tt.stored
				if data == nil {
					data = stored
				}
				exp.WillReturnRows(sqlmock.NewRows([]string{"id", "status", "results"}).AddRow(123, status, data))
			}
			result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "query_backtest_results", Arguments: map[string]any{"id": "123", "query": tt.query}})
			if err != nil {
				t.Fatal(err)
			}
			if tt.wantErr != "" {
				if !result.IsError || !strings.Contains(result.Content[0].(*mcp.TextContent).Text, tt.wantErr) {
					t.Fatalf("expected %s: %+v", tt.wantErr, result)
				}
				if strings.Contains(result.Content[0].(*mcp.TextContent).Text, "private database detail") {
					t.Fatal("database detail leaked")
				}
				return
			}
			if result.IsError {
				t.Fatalf("unexpected error %+v", result)
			}
			got, _ := json.Marshal(result.StructuredContent.(map[string]any)["results"])
			var want any
			if err := json.Unmarshal([]byte(tt.want), &want); err != nil {
				t.Fatal(err)
			}
			normalized, _ := json.Marshal(want)
			if string(got) != string(normalized) {
				t.Fatalf("got %s want %s", got, normalized)
			}
		})
	}
}

func TestQueryBacktestInvalidJQ(t *testing.T) {
	for _, query := range []string{".[", "unknown_function"} {
		ctx, session, _, _, _ := setupMCP(t)
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "query_backtest_results", Arguments: map[string]any{"id": "123", "query": query}})
		if err != nil || !result.IsError {
			t.Fatalf("%v %+v", err, result)
		}
	}
}

func TestGetBacktestStatusFailures(t *testing.T) {
	for _, dbErr := range []error{sql.ErrNoRows, errors.New("private database detail")} {
		ctx, session, mock, _, _ := setupMCP(t)
		mock.ExpectQuery(repository.QueryGetBacktestStatus).WithArgs(int64(123), int64(2)).WillReturnError(dbErr)
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "get_backtest_status", Arguments: map[string]any{"id": "123"}})
		if err != nil || !result.IsError {
			t.Fatalf("%v %+v", err, result)
		}
		message := result.Content[0].(*mcp.TextContent).Text
		if strings.Contains(message, "private database detail") {
			t.Fatal("database detail leaked")
		}
	}
}

func TestRemovedResultsTool(t *testing.T) {
	ctx, session, _, _, _ := setupMCP(t)
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "get_backtest_results", Arguments: map[string]any{"id": "123"}})
	if err == nil && !result.IsError {
		t.Fatal("removed tool accessible")
	}
}

func TestQueryBacktestCancellation(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repo := repository.NewRepository(db, slog.Default())
	mock.ExpectQuery(repository.QueryGetBacktestResults).WithArgs(int64(123), int64(2)).WillReturnRows(sqlmock.NewRows([]string{"id", "status", "results"}).AddRow(123, "COMPLETED", `{}`))
	// Cancellation after SQL returns interrupts jq even when it emits no values.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	timer := time.AfterFunc(20*time.Millisecond, cancel)
	defer timer.Stop()
	_, err = service.QueryBacktestResults(ctx, repo, 123, 2, `def spin: spin; spin`)
	if err == nil {
		t.Fatal("expected cancellation")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
