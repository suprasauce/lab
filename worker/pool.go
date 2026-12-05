package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"optionsbacktest/diagnostics"

	"optionsbacktest/engine"
	"optionsbacktest/models"
	"optionsbacktest/repository"
	"optionsbacktest/scripting"
	"optionsbacktest/utils"
)

const (
	queueCapacity = 100
	workerCount   = 1
)

type WorkerPool struct {
	jobs      chan int64
	startOnce sync.Once
	repo      *repository.Repository
	logger    *slog.Logger
}

func NewWorkerPool(repo *repository.Repository, logger *slog.Logger) *WorkerPool {
	return &WorkerPool{
		jobs:   make(chan int64, queueCapacity),
		repo:   repo,
		logger: logger.With("component", "backtest_worker"),
	}
}

func (p *WorkerPool) Start() {
	p.startOnce.Do(func() {
		for range workerCount {
			go func() {
				for job := range p.jobs {
					p.processJob(job)
				}
			}()
		}
	})
}

func (p *WorkerPool) processJob(id int64) {
	start := time.Now()
	defer func() {
		p.logger.Info("backtest processing finished", "backtest_id", id, "duration", time.Since(start).String())
	}()

	// A queued job outlives the HTTP request that submitted it.
	ctx := context.Background()
	ctx, finishProfile := p.profileJob(ctx, id)
	defer finishProfile()
	fetchDone := diagnostics.Measure(ctx, "stage.fetch_job")
	backtest, err := p.repo.GetBacktest(ctx, id)
	fetchDone()
	if err != nil {
		p.logger.ErrorContext(ctx, "failed to fetch backtest", "backtest_id", id, "error", err)
		return
	}
	loadDone := diagnostics.Measure(ctx, "stage.load_script")
	script, err := scripting.LoadSource(fmt.Sprintf("backtest_%d.star", id), backtest.Script)
	loadDone()
	var result *engine.BacktestResult
	if err == nil {
		executeDone := diagnostics.Measure(ctx, "stage.execute_script")
		result, err = script.Run(ctx, engine.NewEngine(p.repo))
		executeDone()
	}
	var payload []byte
	if err == nil {
		serializeDone := diagnostics.Measure(ctx, "stage.serialize_results")
		payload, err = utils.MarshalBacktestResult(result)
		serializeDone()
	}
	status := models.BacktestCompleted
	if err != nil {
		status = models.BacktestFailed
		payload, _ = json.Marshal(map[string]string{"error": err.Error()})
		p.logger.ErrorContext(ctx, "backtest failed", "backtest_id", id, "error", err)
	}
	persistDone := diagnostics.Measure(ctx, "stage.persist_results")
	if err := p.repo.UpdateBacktest(ctx, id, status, payload); err != nil {
		p.logger.ErrorContext(ctx, "failed to persist backtest result", "backtest_id", id, "error", err)
	}
	persistDone()
}

func (p *WorkerPool) SubmitJob(id int64) {
	p.jobs <- id
}
