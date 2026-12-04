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
}

func GetBacktestStatus(ctx context.Context, repo *repository.Repository, id, userID int64) (BacktestStatus, error) {
	backtest, err := repo.GetBacktestStatus(ctx, id, userID)
	if err != nil {
		return BacktestStatus{}, err
	}
	return BacktestStatus{ID: strconv.FormatInt(backtest.ID, 10), Status: backtest.Status}, nil
}
