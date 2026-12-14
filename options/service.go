package options

import (
	"context"

	"optionsbacktest/models"
	"optionsbacktest/repository"
)

// OptionsService resolves expiries and selects contracts at the current tick.
type OptionsService struct {
	ctx   context.Context
	repo  *repository.Repository
	clock models.Clock
}

func NewOptionsService(ctx context.Context, repo *repository.Repository, clock models.Clock) *OptionsService {
	return &OptionsService{ctx: ctx, repo: repo, clock: clock}
}
