package utils

import (
	"bytes"
	"encoding/json"
	"math"
	"testing"
	"time"

	"optionsbacktest/engine"
	"optionsbacktest/models"
)

func backtestResult() *engine.BacktestResult {
	return &engine.BacktestResult{Simulations: []*engine.SimulationResult{{ID: "1", Positions: []*models.Position{
		{SimulationID: "1", Instrument: &models.Instrument{TradingSymbol: "NIFTY-20260127-25000-CE"}, Quantity: 1, AveragePrice: 29, RealizedPnL: 352125, Trades: []models.Trade{
			{ID: "1/1", SimulationID: "1", TradingSymbol: "NIFTY-20260127-25000-CE", Quantity: -1, Timestamp: time.Date(2026, 1, 1, 3, 45, 0, 0, time.UTC), Price: 12705},
			{ID: "1/2", SimulationID: "1", TradingSymbol: "NIFTY-20260127-25000-CE", Quantity: 1, Timestamp: time.Date(2026, 1, 6, 3, 50, 0, 0, time.UTC), Price: 8010},
			{ID: "1/3", SimulationID: "1", TradingSymbol: "NIFTY-20260127-25000-CE", Quantity: 1, Timestamp: time.Date(2026, 1, 7, 3, 45, 0, 0, time.UTC), Price: 29},
		}},
	}}}}
}

func TestMarshalBacktestResult(t *testing.T) {
	result := backtestResult()
	result.Simulations[0].Positions[0].UnrealizedPnL = -12345
	// History uses the same rupee precision as the final scalar values.
	result.Simulations[0].Positions[0].PnLHistory = []models.PnLPoint{{
		Timestamp:   result.Simulations[0].Positions[0].Trades[0].Timestamp,
		RealizedPnL: 352125,
	}}
	payload, err := MarshalBacktestResult(result)
	if err != nil {
		t.Fatal(err)
	}
	var output struct {
		Simulations []struct {
			ID        string           `json:"id"`
			Positions []map[string]any `json:"positions"`
		} `json:"simulations"`
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.UseNumber()
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&output); err != nil {
		t.Fatal(err)
	}
	if len(output.Simulations) != 1 || output.Simulations[0].ID != "1" || len(output.Simulations[0].Positions) != 1 {
		t.Fatalf("incorrect result: %s", payload)
	}
	position := output.Simulations[0].Positions[0]
	if len(position) != 7 || position["quantity"] != json.Number("1") || position["average_price"] != json.Number("0.29") || position["realized_pnl"] != json.Number("3521.25") || position["unrealized_pnl"] != json.Number("-123.45") {
		t.Fatalf("incorrect position: %v", position)
	}
	if _, exists := position["simulation_id"]; exists {
		t.Fatal("positions should use their parent simulation's ID")
	}
	trades := position["trades"].([]any)
	if len(trades) != 3 {
		t.Fatalf("incorrect nested trades: %v", trades)
	}
	for i, value := range trades {
		if value.(map[string]any)["id"] != result.Simulations[0].Positions[0].Trades[i].ID {
			t.Fatal("trade execution order changed")
		}
	}
	first := trades[0].(map[string]any)
	if len(first) != 4 || first["id"] != "1/1" || first["timestamp"] != "2026-01-01T09:15:00+05:30" || first["price"] != json.Number("127.05") || first["quantity"] != json.Number("-1") {
		t.Fatalf("incorrect fill: %v", first)
	}
	if _, exists := first["simulation_id"]; exists {
		t.Fatal("nested trades should use their parent simulation's ID")
	}
	if _, exists := first["tradingsymbol"]; exists {
		t.Fatal("nested trades should use their parent position's trading symbol")
	}
}

func TestMarshalPositionPnLHistory(t *testing.T) {
	for _, tt := range []struct {
		name    string
		history []models.PnLPoint
		want    string
	}{
		{name: "nil history", want: `[]`},
		{name: "empty history", history: []models.PnLPoint{}, want: `[]`},
		{
			name: "ordered array points with exact paise and IST timestamps",
			history: []models.PnLPoint{
				{Timestamp: time.Date(2026, 1, 1, 3, 50, 0, 0, time.UTC), RealizedPnL: 352125},
				{Timestamp: time.Date(2026, 1, 1, 9, 21, 0, 0, time.FixedZone("IST", 19800)), RealizedPnL: math.MaxInt64},
			},
			want: `[["2026-01-01T09:20:00+05:30",3521.25,0.00],["2026-01-01T09:21:00+05:30",92233720368547758.07,0.00]]`,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			result := backtestResult()
			position := result.Simulations[0].Positions[0]
			position.PnLHistory = tt.history
			before := append([]models.PnLPoint(nil), tt.history...)
			payload, err := MarshalBacktestResult(result)
			if err != nil {
				t.Fatal(err)
			}
			var output struct {
				Simulations []struct {
					Positions []struct {
						History json.RawMessage `json:"pnl_history"`
					} `json:"positions"`
				} `json:"simulations"`
			}
			if err := json.Unmarshal(payload, &output); err != nil {
				t.Fatal(err)
			}
			if string(output.Simulations[0].Positions[0].History) != tt.want {
				t.Fatalf("history=%s; want=%s", output.Simulations[0].Positions[0].History, tt.want)
			}
			for i, point := range before {
				if point != position.PnLHistory[i] {
					t.Fatal("serialization mutated engine history")
				}
			}
		})
	}
}

func TestMarshalBacktestResultEmpty(t *testing.T) {
	payload, err := MarshalBacktestResult(&engine.BacktestResult{})
	if err != nil {
		t.Fatal(err)
	}
	if string(payload) != `{"simulations":[]}` {
		t.Fatalf("unexpected empty result: %s", payload)
	}
}

func TestMarshalBacktestResultRejectsNil(t *testing.T) {
	missingInstrument := backtestResult()
	missingInstrument.Simulations[0].Positions[0].Instrument = nil
	for _, result := range []*engine.BacktestResult{nil, {Simulations: []*engine.SimulationResult{nil}}, {Simulations: []*engine.SimulationResult{{Positions: []*models.Position{nil}}}}, missingInstrument} {
		if _, err := MarshalBacktestResult(result); err == nil {
			t.Fatal("expected invalid result error")
		}
	}
}

func TestResultsPreserveSeparateSimulations(t *testing.T) {
	result := backtestResult()
	result.Simulations[0].Positions = append(result.Simulations[0].Positions, &models.Position{
		SimulationID: "1", Instrument: &models.Instrument{TradingSymbol: "NIFTY-20260127-25000-PE"},
		Trades: []models.Trade{{ID: "1/4", SimulationID: "1", TradingSymbol: "NIFTY-20260127-25000-PE", Quantity: -1, Price: 500}},
	})
	// A second simulation may use the same symbol and local order sequence.
	result.Simulations = append(result.Simulations, &engine.SimulationResult{ID: "2", Positions: []*models.Position{
		{SimulationID: "2", Instrument: &models.Instrument{TradingSymbol: "NIFTY-20260127-25000-CE"}, Quantity: 0, RealizedPnL: -10000, Trades: []models.Trade{
			{ID: "2/1", SimulationID: "2", TradingSymbol: "NIFTY-20260127-25000-CE", Quantity: 1, Price: 100},
		}},
	}})
	for i, position := range []*models.Position{result.Simulations[0].Positions[0], result.Simulations[0].Positions[1], result.Simulations[1].Positions[0]} {
		position.PnLHistory = []models.PnLPoint{{Timestamp: time.Date(2026, 1, 1, 9, 16, 0, 0, time.UTC), RealizedPnL: models.Price((i + 1) * 100)}}
	}
	payload, err := MarshalBacktestResult(result)
	if err != nil {
		t.Fatal(err)
	}
	var output struct {
		Simulations []backtestSimulation `json:"simulations"`
	}
	if err := json.Unmarshal(payload, &output); err != nil {
		t.Fatal(err)
	}
	if len(output.Simulations) != 2 || output.Simulations[0].ID != "1" || output.Simulations[1].ID != "2" {
		t.Fatalf("incorrect simulations: %s", payload)
	}
	first, second := output.Simulations[0].Positions, output.Simulations[1].Positions
	if len(first) != 2 || len(second) != 1 || len(first[0].Trades) != 3 || len(first[1].Trades) != 1 || first[1].Trades[0].ID != "1/4" || len(second[0].Trades) != 1 || second[0].Trades[0].ID != "2/1" {
		t.Fatalf("incorrect totals or identity: %s", payload)
	}
	for i, position := range []backtestPosition{first[0], first[1], second[0]} {
		if len(position.PnLHistory) != 1 || position.PnLHistory[0][1] != float64(i+1) {
			t.Fatal("serialization mixed position histories")
		}
	}
}

func TestPositionWithoutTradesHasEmptyArray(t *testing.T) {
	result := backtestResult()
	result.Simulations[0].Positions[0].Trades = nil
	payload, err := MarshalBacktestResult(result)
	if err != nil {
		t.Fatal(err)
	}
	var output struct {
		Simulations []struct {
			Positions []struct {
				Trades json.RawMessage `json:"trades"`
			} `json:"positions"`
		} `json:"simulations"`
	}
	if err := json.Unmarshal(payload, &output); err != nil {
		t.Fatal(err)
	}
	if string(output.Simulations[0].Positions[0].Trades) != "[]" {
		t.Fatalf("expected empty nested trades, got %s", output.Simulations[0].Positions[0].Trades)
	}
}

func TestSimulationWithoutPositionsIsPreserved(t *testing.T) {
	payload, err := MarshalBacktestResult(&engine.BacktestResult{Simulations: []*engine.SimulationResult{{ID: "1"}}})
	if err != nil {
		t.Fatal(err)
	}
	if string(payload) != `{"simulations":[{"id":"1","positions":[]}]}` {
		t.Fatalf("empty simulation was lost or positions is null: %s", payload)
	}
}
