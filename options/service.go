package options

import (
	"context"

	"optionsbacktest/marketdata"
	"optionsbacktest/models"
	"optionsbacktest/repository"
)

// OptionsService resolves expiries and selects contracts at the current tick.
type OptionsService struct {
	ctx   context.Context
	repo  *repository.Repository
	clock models.Clock
	data  *marketdata.Service
}

func NewOptionsService(ctx context.Context, repo *repository.Repository, clock models.Clock, data *marketdata.Service) *OptionsService {
	return &OptionsService{ctx: ctx, repo: repo, clock: clock, data: data}
}
