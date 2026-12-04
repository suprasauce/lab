package tests

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"optionsbacktest/controller"
	"optionsbacktest/repository"
	"optionsbacktest/worker"
)

func setupMCP(t *testing.T) (context.Context, *mcp.ClientSession, sqlmock.Sqlmock, *worker.WorkerPool, *httptest.Server) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		mock.ExpectClose()
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	repo := repository.NewRepository(db, logger)
	pool := worker.NewWorkerPool(repo, logger)
	mux := http.NewServeMux()
	mux.Handle("/mcp", controller.NewMCPHandler(repo, pool, 2, logger))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	client := mcp.NewClient(&mcp.Implementation{Name: "lab-test", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: server.URL + "/mcp"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	return ctx, session, mock, pool, server
}

func TestMCPListsTools(t *testing.T) {
	ctx, session, _, _, _ := setupMCP(t)
	result, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Tools) != 3 {
		t.Fatalf("unexpected tools: %+v", result.Tools)
	}
	names := map[string]bool{}
	for _, tool := range result.Tools {
		names[tool.Name] = true
	}
	if !names["submit_backtest"] || !names["get_documentation"] || !names["get_backtest_results"] {
		t.Fatalf("unexpected tools: %v", names)
	}
}

func TestSubmitBacktestQueuesWithoutExecuting(t *testing.T) {
	ctx, session, mock, pool, _ := setupMCP(t)
	// Deliberately invalid Starlark: only the worker should compile it.
	script := "not valid Starlark!"
	mock.ExpectQuery(repository.QueryCreateBacktest).WithArgs(int64(2), script).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(123))).RowsWillBeClosed()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "submit_backtest", Arguments: map[string]any{"script": script}})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("submission failed: %+v", result)
	}
	output, ok := result.StructuredContent.(map[string]any)
	if !ok || len(output) != 1 || output["id"] != "123" {
		t.Fatalf("unexpected output: %#v", result.StructuredContent)
	}
	// Start the consumer after submission, proving the ID was queued.
	mock.ExpectQuery(repository.QueryPendingBacktestIDs).
		WillReturnRows(sqlmock.NewRows([]string{"id"})).RowsWillBeClosed()
	mock.ExpectQuery(repository.QueryGetBacktest).WithArgs(int64(123)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "script"}).AddRow(int64(123), script)).RowsWillBeClosed()
	mock.ExpectExec(repository.QueryUpdateBacktest).WithArgs(int64(123), "FAILED", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := pool.Start(); err != nil {
		t.Fatal(err)
	}
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for mock.ExpectationsWereMet() != nil {
		select {
		case <-tick.C:
		case <-deadline.C:
			t.Fatal("worker did not consume queued backtest")
		}
	}
}

func TestSubmitBacktestRejectsInvalidArguments(t *testing.T) {
	for name, arguments := range map[string]map[string]any{
		"missing": {}, "empty": {"script": ""}, "whitespace": {"script": " \n\t"},
		"wrong type": {"script": 123}, "unexpected user": {"script": "pass", "user_id": 9},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, session, _, _, _ := setupMCP(t)
			result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "submit_backtest", Arguments: arguments})
			if err == nil && !result.IsError {
				t.Fatalf("invalid arguments accepted: %#v", arguments)
			}
		})
	}
}

func TestSubmitBacktestDatabaseFailure(t *testing.T) {
	ctx, session, mock, _, _ := setupMCP(t)
	mock.ExpectQuery(repository.QueryCreateBacktest).WithArgs(int64(2), "pass").
		WillReturnError(errors.New("private database detail"))
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "submit_backtest", Arguments: map[string]any{"script": "pass"}})
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsError || len(result.Content) != 1 {
		t.Fatalf("expected tool error: %+v", result)
	}
	message := result.Content[0].(*mcp.TextContent).Text
	if !strings.Contains(message, "backtest submission failed") || strings.Contains(message, "private database detail") {
		t.Fatalf("unexpected error: %s", message)
	}
}

func TestRESTSubmissionRemoved(t *testing.T) {
	_, _, _, _, server := setupMCP(t)
	response, err := server.Client().Post(server.URL+"/api/backtests", "application/json", strings.NewReader(`{"script":"pass"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", response.StatusCode)
	}
}
