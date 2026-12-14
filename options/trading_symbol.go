package options

import (
	"fmt"
	"time"
)

// GetTradingSymbol accepts an underlying symbol and CE or PE option type.
// Market data used for selection must be available at the simulation timestamp.
func (s *OptionsService) GetTradingSymbol(
	underlying string,
	expiry time.Time,
	optionType string,
	filter Filter,
) (string, error) {
	if filter.Tolerance != nil {
		if filter.Type != "delta" {
			return "", fmt.Errorf("tolerance is only supported for delta filters")
		}
		if !finite(*filter.Tolerance) || *filter.Tolerance < 0 {
			return "", fmt.Errorf("tolerance must be finite and nonnegative")
		}
	}
	at := s.clock.Now()
	if err := s.repo.EnsureOptionChain(s.ctx, underlying, expiry); err != nil {
		return "", fmt.Errorf("ensure option chain: %w", err)
	}
	switch filter.Type {
	case "delta":
		return s.getSymbolByDelta(s.ctx, underlying, expiry, optionType, filter.Value, at, filter.Tolerance)
	case "offset":
		return s.getSymbolByOffset(s.ctx, underlying, expiry, optionType, filter.Value, at)
	case "price":
		return s.getSymbolByPrice(underlying, expiry, optionType, filter.Value, at)
	default:
		return "", fmt.Errorf("unsupported option filter type: %s", filter.Type)
	}
}
