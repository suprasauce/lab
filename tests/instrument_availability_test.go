package tests

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"optionsbacktest/repository"
)

func TestGetAvailableInstruments(t *testing.T) {
	day := func(s string) time.Time { d, _ := time.Parse(time.DateOnly, s); return d }
	columns := []string{"symbol", "available_from", "available_to", "type", "option_from", "option_to"}
	for _, tt := range []struct {
		name string
		rows *sqlmock.Rows
		want string
	}{
		{"ranges", sqlmock.NewRows(columns).
			AddRow("NIFTY", day("2018-12-17"), day("2026-12-08"), "MONTHLY", day("2019-01-31"), day("2026-11-23")).
			AddRow("NIFTY", day("2018-12-17"), day("2026-12-08"), "WEEKLY", day("2019-02-14"), day("2026-12-08")),
			`{"instruments":[{"symbol":"NIFTY","available_from":"2018-12-17","available_to":"2026-12-08","options":[{"type":"MONTHLY","available_from":"2019-01-31","available_to":"2026-11-23"},{"type":"WEEKLY","available_from":"2019-02-14","available_to":"2026-12-08"}]}]}`},
		{"empty database", sqlmock.NewRows(columns), `{"instruments":[]}`},
		{"underlying without fetched options", sqlmock.NewRows(columns).
			AddRow("NIFTY", day("2026-01-01"), day("2026-01-02"), nil, nil, nil),
			`{"instruments":[{"symbol":"NIFTY","available_from":"2026-01-01","available_to":"2026-01-02","options":[]}]}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, session, mock, _, _ := setupMCP(t)
			mock.ExpectQuery(repository.QueryGetAvailableInstruments).WillReturnRows(tt.rows)
			result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "get_available_instruments", Arguments: map[string]any{}})
			if err != nil || result.IsError {
				t.Fatalf("%v %+v", err, result)
			}
			var want any
			if err := json.Unmarshal([]byte(tt.want), &want); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(result.StructuredContent, want) {
				t.Fatalf("got %#v; want %#v", result.StructuredContent, want)
			}
		})
	}
}

func TestGetAvailableInstrumentsErrors(t *testing.T) {
	ctx, session, mock, _, _ := setupMCP(t)
	mock.ExpectQuery(repository.QueryGetAvailableInstruments).WillReturnError(errors.New("private database detail"))
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "get_available_instruments"})
	if err != nil || !result.IsError {
		t.Fatalf("%v %+v", err, result)
	}
	if strings.Contains(result.Content[0].(*mcp.TextContent).Text, "private") {
		t.Fatal("database error leaked")
	}
}

func TestGetAvailableInstrumentsRejectsArguments(t *testing.T) {
	ctx, session, _, _, _ := setupMCP(t)
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "get_available_instruments", Arguments: map[string]any{"symbol": "NIFTY"}})
	if err == nil && !result.IsError {
		t.Fatal("unexpected argument accepted")
	}
}
