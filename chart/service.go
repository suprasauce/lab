package chart

import (
	"context"

	"optionsbacktest/models"
	"optionsbacktest/repository"
)

type ChartService struct {
	ctx        context.Context
	repo       *repository.Repository
	clock      models.Clock
	indicators map[string]interface{}
}

func NewChartService(ctx context.Context, repo *repository.Repository, clock models.Clock) *ChartService {
	return &ChartService{ctx: ctx, repo: repo, clock: clock, indicators: make(map[string]interface{})}
}
