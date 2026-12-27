package options

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"optionsbacktest/marketdata"
	"optionsbacktest/models"
	"optionsbacktest/repository"
)

func TestDeltaSelectionClosestCurrentCandidate(t *testing.T) {
	for _, kind := range []models.OptionType{models.Call, models.Put} {
		for _, scenario := range []string{"closest", "missing", "invalid premium", "database error", "tolerance accepted", "tolerance boundary", "tolerance rejected", "zero tolerance"} {
			t.Run(string(kind)+"/"+scenario, func(t *testing.T) {
				db, mock, err := sqlmock.New()
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()
				repo := repository.NewRepository(db, slog.New(slog.NewTextHandler(io.Discard, nil)))
				expiry := time.Date(2026, 1, 27, 0, 0, 0, 0, marketLocation)
				at := time.Date(2026, 1, 5, 9, 35, 0, 0, marketLocation)
				service := NewOptionsService(t.Context(), repo, &testClock{at: at}, marketdata.New(t.Context(), repo))
				bar := at
				years, _ := TimeToExpiry(at, expiry.Add(15*time.Hour+30*time.Minute))
				optionType := "CE"
				if kind == models.Put {
					optionType = "PE"
				}
				mock.ExpectQuery("SELECT e.id, e.option_chain_fetched").WithArgs("NIFTY", expiry).
					WillReturnRows(sqlmock.NewRows([]string{"id", "option_chain_fetched"}).AddRow(9, true))
				mock.ExpectQuery("FROM lab.underlyings").WithArgs("NIFTY").
					WillReturnRows(sqlmock.NewRows([]string{"id", "symbol"}).AddRow(1, "NIFTY"))
				mock.ExpectQuery("FROM lab.underlying_candles").WithArgs(int64(1), "1m", sqlmock.AnyArg(), sqlmock.AnyArg()).
					WillReturnRows(sqlmock.NewRows([]string{"start_time", "timeframe", "open", "high", "low", "close", "volume"}).AddRow(bar, "1m", 2500000, 2600000, 2300000, 2400000, 0))
				rows := sqlmock.NewRows([]string{"tradingsymbol", "strike_price", "open"})
				want, best := "", math.Inf(1)
				if scenario == "closest" || strings.HasPrefix(scenario, "tolerance") || scenario == "zero tolerance" {
					for _, strike := range []float64{24000, 25000, 26000, 27000} {
						premium, err := BlackScholesPrice(25000, strike, years, 0.2, kind)
						if err != nil {
							t.Fatal(err)
						}
						paise := int64(math.Round(premium * 100))
						delta, err := DeltaFromPremium(25000, strike, float64(paise)/100, years, kind)
						if err != nil {
							t.Fatal(err)
						}
						symbol := fmt.Sprintf("NIFTY-20260127-%.0f-%s", strike, optionType)
						rows.AddRow(symbol, int64(strike*100), paise)
						if difference := math.Abs(math.Abs(delta) - 0.2); difference < best {
							want, best = symbol, difference
						}
					}
					// An invalid premium must not prevent selection of another candidate.
					rows.AddRow("invalid", 2500000, -100)
				}
				if scenario == "invalid premium" {
					rows.AddRow("invalid", 2500000, -100)
				}
				query := mock.ExpectQuery("SELECT c.tradingsymbol, c.strike_price, oc.open").WithArgs(int64(1), expiry, string(kind), bar)
				failure := errors.New("database unavailable")
				if scenario == "database error" {
					query.WillReturnError(failure)
				} else {
					query.WillReturnRows(rows)
				}
				filter := Filter{Type: "delta", Value: 0.2}
				switch scenario {
				case "tolerance accepted":
					tolerance := best + 0.01
					filter.Tolerance = &tolerance
				case "tolerance boundary":
					tolerance := best
					filter.Tolerance = &tolerance
				case "tolerance rejected":
					tolerance := best / 2
					filter.Tolerance = &tolerance
					want = ""
				case "zero tolerance":
					tolerance := 0.0
					filter.Tolerance = &tolerance
					want = ""
				}
				got, err := service.GetTradingSymbol("NIFTY", expiry, optionType, filter)
				if scenario == "database error" {
					if !errors.Is(err, failure) {
						t.Fatalf("error=%v", err)
					}
				} else if err != nil || got != want {
					t.Fatalf("symbol=%q error=%v; want %q", got, err, want)
				}
				if err := mock.ExpectationsWereMet(); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestDeltaTargetRange(t *testing.T) {
	for _, target := range []float64{0.09, 1.01, math.NaN(), math.Inf(1)} {
		service := NewOptionsService(t.Context(), nil, &testClock{}, nil)
		if _, err := service.getSymbolByDelta(context.Background(), "NIFTY", time.Time{}, "CE", target, time.Time{}, nil); err == nil {
			t.Fatalf("expected invalid target error for %v", target)
		}
	}
	for _, target := range []float64{0.10, 1.0} {
		t.Run(fmt.Sprint(target), func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			failure := errors.New("lookup reached")
			mock.ExpectQuery("FROM lab.underlyings").WithArgs("NIFTY").WillReturnError(failure)
			repo := repository.NewRepository(db, slog.New(slog.NewTextHandler(io.Discard, nil)))
			service := NewOptionsService(t.Context(), repo, &testClock{}, marketdata.New(t.Context(), repo))
			_, err = service.getSymbolByDelta(context.Background(), "NIFTY", time.Time{}, "CE", target, time.Time{}, nil)
			if !errors.Is(err, failure) {
				t.Fatalf("valid boundary rejected: %v", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
