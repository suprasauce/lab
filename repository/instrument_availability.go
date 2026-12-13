package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"optionsbacktest/models"
)

func (r *Repository) GetAvailableInstruments(ctx context.Context) ([]models.InstrumentAvailability, error) {
	rows, err := r.db.QueryContext(ctx, QueryGetAvailableInstruments)
	if err != nil {
		return nil, fmt.Errorf("query available instruments: %w", err)
	}
	defer rows.Close()
	instruments := make([]models.InstrumentAvailability, 0)
	for rows.Next() {
		var symbol string
		var first, last time.Time
		var optionFirst, optionLast sql.NullTime
		var kind sql.NullString
		if err := rows.Scan(&symbol, &first, &last, &kind, &optionFirst, &optionLast); err != nil {
			return nil, fmt.Errorf("scan available instruments: %w", err)
		}
		if len(instruments) == 0 || instruments[len(instruments)-1].Symbol != symbol {
			instruments = append(instruments, models.InstrumentAvailability{
				Symbol: symbol, AvailabilityRange: availabilityRange(first, last),
				Options: make([]models.OptionAvailability, 0),
			})
		}
		if kind.Valid {
			i := &instruments[len(instruments)-1]
			i.Options = append(i.Options, models.OptionAvailability{Type: kind.String, AvailabilityRange: availabilityRange(optionFirst.Time, optionLast.Time)})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate available instruments: %w", err)
	}
	return instruments, nil
}

func availabilityRange(first, last time.Time) models.AvailabilityRange {
	return models.AvailabilityRange{AvailableFrom: first.Format(time.DateOnly), AvailableTo: last.Format(time.DateOnly)}
}
