package service

import (
	"context"

	"optionsbacktest/models"
	"optionsbacktest/repository"
)

type AvailableInstruments struct {
	Instruments []models.InstrumentAvailability `json:"instruments"`
}

func GetAvailableInstruments(ctx context.Context, repo *repository.Repository) (AvailableInstruments, error) {
	instruments, err := repo.GetAvailableInstruments(ctx)
	return AvailableInstruments{Instruments: instruments}, err
}
