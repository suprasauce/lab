package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"optionsbacktest/models"
	"optionsbacktest/repository"
)

type BacktestResults struct {
	ID      string                `json:"id"`
	Status  models.BacktestStatus `json:"status"`
	Results json.RawMessage       `json:"results,omitempty"`
	Error   string                `json:"error,omitempty"`
}

func GetBacktestResults(ctx context.Context, repo *repository.Repository, id, userID int64) (BacktestResults, error) {
	backtest, err := repo.GetBacktestResults(ctx, id, userID)
	if err != nil {
		return BacktestResults{}, err
	}
	output := BacktestResults{ID: strconv.FormatInt(backtest.ID, 10), Status: backtest.Status}
	switch backtest.Status {
	case models.BacktestPending:
	case models.BacktestCompleted:
		if len(backtest.Results) == 0 || string(backtest.Results) == "null" {
			return BacktestResults{}, fmt.Errorf("completed backtest %d has no results", id)
		}
		output.Results = backtest.Results
	case models.BacktestFailed:
		var failure struct {
			Error string `json:"error"`
		}
		if err := json.Unmarshal(backtest.Results, &failure); err != nil {
			return BacktestResults{}, fmt.Errorf("decode backtest %d failure: %w", id, err)
		}
		if failure.Error == "" {
			return BacktestResults{}, fmt.Errorf("failed backtest %d has no error", id)
		}
		output.Error = failure.Error
	default:
		return BacktestResults{}, fmt.Errorf("unexpected backtest status %q", backtest.Status)
	}
	return output, nil
}
