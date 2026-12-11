package service

import (
	"context"
	"optionsbacktest/models"
	"optionsbacktest/repository"
	"strconv"
)

type BacktestStatus struct {
	ID     string                `json:"id"`
	Status models.BacktestStatus `json:"status"`
	Error  string                `json:"error,omitempty"`
}

func GetBacktestStatus(ctx context.Context, repo *repository.Repository, id, userID int64) (BacktestStatus, error) {
	backtest, err := repo.GetBacktestStatus(ctx, id, userID)
	if err != nil {
		return BacktestStatus{}, err
	}
	result := BacktestStatus{ID: strconv.FormatInt(backtest.ID, 10), Status: backtest.Status}
	if backtest.Status == models.BacktestFailed {
		result.Error = backtest.Error
	}
	return result, nil
}
