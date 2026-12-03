package service

import (
	"context"
	"fmt"
	"strings"

	"optionsbacktest/repository"
	"optionsbacktest/worker"
)

// SubmitBacktest saves the script and queues its ID for background execution.
func SubmitBacktest(ctx context.Context, repo *repository.Repository, pool *worker.WorkerPool, userID int64, source string) (int64, error) {
	if strings.TrimSpace(source) == "" {
		return 0, fmt.Errorf("script must not be empty")
	}
	id, err := repo.CreateBacktest(ctx, userID, source)
	if err != nil {
		return 0, err
	}
	pool.SubmitJob(id)
	return id, nil
}
