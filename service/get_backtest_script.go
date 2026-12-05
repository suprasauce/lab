package service

import (
	"context"
	"optionsbacktest/repository"
	"strconv"
)

type BacktestScript struct {
	ID     string `json:"id"`
	Script string `json:"script"`
}

func GetBacktestScript(ctx context.Context, repo *repository.Repository, id, userID int64) (BacktestScript, error) {
	backtest, err := repo.GetBacktestScript(ctx, id, userID)
	if err != nil {
		return BacktestScript{}, err
	}
	return BacktestScript{ID: strconv.FormatInt(backtest.ID, 10), Script: backtest.Script}, nil
}
