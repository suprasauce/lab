package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/itchyny/gojq"
	"optionsbacktest/models"
	"optionsbacktest/repository"
)

const queryTimeout = 5 * time.Second
const maxQueryOutputBytes = 64 * 1024
const maxQueryOutputs = 1000

// QueryBacktestResults returns all values emitted by jq as a JSON array.
func QueryBacktestResults(ctx context.Context, repo *repository.Repository, id, userID int64, expression string) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	query, err := gojq.Parse(expression)
	if err != nil {
		return nil, fmt.Errorf("invalid jq query: %w", err)
	}
	code, err := gojq.Compile(query)
	if err != nil {
		return nil, fmt.Errorf("invalid jq query: %w", err)
	}
	backtest, err := repo.GetBacktestResults(ctx, id, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve backtest results")
	}
	if backtest.Status != models.BacktestCompleted {
		return nil, fmt.Errorf("backtest is %s; results require COMPLETED status", backtest.Status)
	}
	var input any
	if err := json.Unmarshal(backtest.Results, &input); err != nil || input == nil {
		return nil, fmt.Errorf("saved backtest results are missing or invalid")
	}
	output := []byte{'['}
	count := 0
	iter := code.RunWithContext(ctx, input)
	for {
		value, ok := iter.Next()
		if !ok {
			break
		}
		if err, ok := value.(error); ok {
			return nil, fmt.Errorf("jq query failed: %w", err)
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, fmt.Errorf("encode jq output: %w", err)
		}
		if count >= maxQueryOutputs || len(output)+len(encoded)+2 > maxQueryOutputBytes {
			return nil, fmt.Errorf("jq output exceeds limits; narrow the query (maximum 1000 outputs and 64 KiB)")
		}
		if count > 0 {
			output = append(output, ',')
		}
		output = append(output, encoded...)
		count++
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("jq query canceled or timed out: %w", err)
	}
	return append(output, ']'), nil
}
