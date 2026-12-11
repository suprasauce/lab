package repository

import (
	"context"
	"database/sql"
	"fmt"

	"optionsbacktest/models"
)

func (r *Repository) CreateBacktest(ctx context.Context, userID int64, script string) (int64, error) {
	var id int64
	if err := r.db.QueryRowContext(ctx, QueryCreateBacktest, userID, script).Scan(&id); err != nil {
		return 0, fmt.Errorf("create backtest: %w", err)
	}
	return id, nil
}

func (r *Repository) GetBacktest(ctx context.Context, id int64) (models.Backtest, error) {
	var backtest models.Backtest
	if err := r.db.QueryRowContext(ctx, QueryGetBacktest, id).Scan(&backtest.ID, &backtest.Script); err != nil {
		return models.Backtest{}, fmt.Errorf("get backtest %d: %w", id, err)
	}
	return backtest, nil
}

func (r *Repository) UpdateBacktest(ctx context.Context, id int64, status models.BacktestStatus, results []byte) error {
	result, err := r.db.ExecContext(ctx, QueryUpdateBacktest, id, status, string(results))
	if err != nil {
		return fmt.Errorf("update backtest %d: %w", id, err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("update backtest %d affected rows: %w", id, err)
	}
	if count == 0 {
		return fmt.Errorf("update backtest %d: %w", id, sql.ErrNoRows)
	}
	return nil
}

func (r *Repository) GetBacktestResults(ctx context.Context, id, userID int64) (models.Backtest, error) {
	var backtest models.Backtest
	var results []byte
	if err := r.db.QueryRowContext(ctx, QueryGetBacktestResults, id, userID).
		Scan(&backtest.ID, &backtest.Status, &results); err != nil {
		return models.Backtest{}, fmt.Errorf("get backtest %d results: %w", id, err)
	}
	backtest.Results = results
	return backtest, nil
}

func (r *Repository) GetBacktestStatus(ctx context.Context, id, userID int64) (models.Backtest, error) {
	var backtest models.Backtest
	if err := r.db.QueryRowContext(ctx, QueryGetBacktestStatus, id, userID).Scan(&backtest.ID, &backtest.Status, &backtest.Error); err != nil {
		return models.Backtest{}, fmt.Errorf("get backtest %d status: %w", id, err)
	}
	return backtest, nil
}

func (r *Repository) GetBacktestScript(ctx context.Context, id, userID int64) (models.Backtest, error) {
	var backtest models.Backtest
	if err := r.db.QueryRowContext(ctx, QueryGetBacktestScript, id, userID).Scan(&backtest.ID, &backtest.Script); err != nil {
		return models.Backtest{}, fmt.Errorf("get backtest %d script: %w", id, err)
	}
	return backtest, nil
}
