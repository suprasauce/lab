package options

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"optionsbacktest/repository"
)

// GetExpiries discovers stored option expiries over an inclusive calendar range.
// It can run before a simulation starts because both dates are explicit.
func GetExpiries(ctx context.Context, repo *repository.Repository, symbol string, start, end time.Time, expiryType string) ([]time.Time, error) {
	underlying, err := repo.GetUnderlying(ctx, symbol)
	if err != nil {
		return nil, fmt.Errorf("resolve underlying: %w", err)
	}
	return repo.GetExpiries(ctx, underlying.ID, start, end, expiryType)
}

// GetExpiry resolves an expiry relative to the current tick, or nil if no expiry matches.
func (s *OptionsService) GetExpiry(underlying, expiryType string, offset int) (*time.Time, error) {
	expiry, err := s.repo.GetExpiry(s.ctx, underlying, expiryType, s.clock.Now(), offset)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &expiry, nil
}
