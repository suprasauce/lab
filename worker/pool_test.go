package worker

import (
	"bytes"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"optionsbacktest/models"
	"optionsbacktest/repository"
)

const validScript = `
def run(ctx):
    for expiry in ctx.get_expiries(underlying="NIFTY", start="2026-01-01", end="2026-01-31"):
        ctx.clear_state()
        ctx.simulate(start_date=date.add(expiry.date, -45), end_date=expiry.date, on_candle=on_candle)

def on_candle(ctx):
    if ctx.time == "09:15":
        ctx.state["entry"] = ctx.place_trade(tradingsymbol="NIFTY-20260127-22650-CE", quantity=-1, price=100)
    if ctx.time == "09:16":
        if "entry" in ctx.state:
            ctx.place_trade(tradingsymbol="NIFTY-20260127-22650-CE", quantity=1, price=80)
`

func newPoolTest(t *testing.T) (*WorkerPool, sqlmock.Sqlmock, *bytes.Buffer) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for range db.Stats().OpenConnections {
			mock.ExpectClose()
		}
		if err := db.Close(); err != nil {
			t.Error(err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
	logs := new(bytes.Buffer)
	logger := slog.New(slog.NewJSONHandler(logs, nil))
	return NewWorkerPool(repository.NewRepository(db, logger), logger), mock, logs
}

type capturedJSON struct{ value *map[string]any }

func (c capturedJSON) Match(value driver.Value) bool {
	text, ok := value.(string)
	if !ok {
		return false
	}
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.UseNumber()
	return decoder.Decode(c.value) == nil
}

func TestProcessJobStoresCompletedResults(t *testing.T) {
	pool, mock, logs := newPoolTest(t)
	mock.ExpectQuery(regexp.QuoteMeta(repository.QueryGetBacktest)).WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "script"}).AddRow(int64(1), validScript))
	mock.ExpectQuery("FROM lab.underlyings").WithArgs("NIFTY").
		WillReturnRows(sqlmock.NewRows([]string{"id", "symbol"}).AddRow(int64(7), "NIFTY"))
	mock.ExpectQuery("FROM lab.option_expiry").WithArgs(int64(7),
		time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC), "").
		WillReturnRows(sqlmock.NewRows([]string{"expiry_date"}).AddRow(workerExpiry()))

	session := time.Date(2026, 1, 5, 0, 0, 0, 0, workerExpiry().Location())
	for day := workerExpiry().AddDate(0, 0, -45); !day.After(workerExpiry()); day = day.AddDate(0, 0, 1) {
		first := workerCandleRows()
		if !day.After(session) {
			first = workerCandleRows().AddRow(session.Add(9*time.Hour+15*time.Minute), "1m", 2253000, 2253000, 2253000, 2253000, 0)
		}
		mock.ExpectQuery("FROM lab.underlying_candles").WithArgs(int64(1), "1m", day.Add(9*time.Hour+15*time.Minute)).
			WillReturnRows(first)
		if !day.Equal(session) {
			continue
		}
		for tick := 1; tick <= 375; tick++ {
			start := session.Add(9*time.Hour + 15*time.Minute + time.Duration(tick-1)*time.Minute)
			if tick == 1 {
				mock.ExpectQuery("FROM lab.underlyings").WithArgs("NIFTY-20260127-22650-CE").
					WillReturnRows(sqlmock.NewRows([]string{"id", "symbol"}))
				mock.ExpectQuery("FROM lab.option_contracts").WithArgs("NIFTY-20260127-22650-CE").
					WillReturnRows(workerContractRows())
				mock.ExpectQuery("FROM lab.option_candles").WithArgs(int64(101), "1m", start, start).
					WillReturnRows(workerCandleRows().AddRow(start, "1m", 10000, 10000, 10000, 10000, 0))
			}
			if tick == 2 {
				mock.ExpectQuery("FROM lab.option_candles").WithArgs(int64(101), "1m", start, start).
					WillReturnRows(workerCandleRows().AddRow(start, "1m", 8000, 8000, 8000, 8000, 0))
			}
		}
	}
	var payload map[string]any
	mock.ExpectExec(regexp.QuoteMeta(repository.QueryUpdateBacktest)).
		WithArgs(int64(1), string(models.BacktestCompleted), capturedJSON{&payload}).
		WillReturnResult(sqlmock.NewResult(0, 1))

	pool.processJob(1)

	if payload == nil {
		t.Fatalf("completed results were not stored: %s", logs)
	}
	if len(payload) != 1 {
		t.Fatalf("unexpected result fields: %v", payload)
	}
	simulations := payload["simulations"].([]any)
	if len(simulations) != 1 || simulations[0].(map[string]any)["id"] != "1" {
		t.Fatalf("incorrect simulations: %v", simulations)
	}
	positions := simulations[0].(map[string]any)["positions"].([]any)
	if len(positions) != 1 {
		t.Fatalf("incorrect positions: %v", positions)
	}
	position := positions[0].(map[string]any)
	trades := position["trades"].([]any)
	if len(trades) != 2 {
		t.Fatalf("incorrect fill count: %d", len(trades))
	}
	entry, exit := trades[0].(map[string]any), trades[1].(map[string]any)
	if entry["id"] != "1/1" || entry["quantity"] != json.Number("-1") || entry["price"] != json.Number("100.00") || exit["price"] != json.Number("80.00") || exit["timestamp"] != "2026-01-05T09:16:00+05:30" {
		t.Fatalf("incorrect fills: %v", trades)
	}
	if len(positions) != 1 || position["quantity"] != json.Number("0") || position["realized_pnl"] != json.Number("1500.00") {
		t.Fatalf("incorrect position: %v", positions)
	}
	history, ok := simulations[0].(map[string]any)["pnl_history"].([]any)
	if !ok || len(history) == 0 {
		t.Fatal("worker did not persist simulation P&L history")
	}
	last, ok := history[len(history)-1].([]any)
	if !ok || len(last) != 3 || last[1] != json.Number("1500.00") || last[2] != json.Number("0.00") {
		t.Fatalf("incorrect final history snapshot: %v", last)
	}
}

func TestProcessJobInvalidScriptFails(t *testing.T) {
	pool, mock, _ := newPoolTest(t)
	mock.ExpectQuery(regexp.QuoteMeta(repository.QueryGetBacktest)).WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "script"}).AddRow(int64(1), "def broken("))
	var payload map[string]any
	mock.ExpectExec(regexp.QuoteMeta(repository.QueryUpdateBacktest)).
		WithArgs(int64(1), string(models.BacktestFailed), capturedJSON{&payload}).
		WillReturnResult(sqlmock.NewResult(0, 1))

	pool.processJob(1)

	if len(payload) != 1 || !strings.Contains(payload["error"].(string), "load strategy") {
		t.Fatalf("failure details not stored: %v", payload)
	}
}

func TestProcessJobExecutionErrorFails(t *testing.T) {
	pool, mock, _ := newPoolTest(t)
	mock.ExpectQuery(regexp.QuoteMeta(repository.QueryGetBacktest)).WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "script"}).AddRow(int64(1), validScript))
	mock.ExpectQuery("FROM lab.underlyings").WithArgs("NIFTY").WillReturnError(errors.New("market data unavailable"))
	var payload map[string]any
	mock.ExpectExec(regexp.QuoteMeta(repository.QueryUpdateBacktest)).
		WithArgs(int64(1), string(models.BacktestFailed), capturedJSON{&payload}).
		WillReturnResult(sqlmock.NewResult(0, 1))

	pool.processJob(1)

	if len(payload) != 1 || !strings.Contains(payload["error"].(string), "market data unavailable") {
		t.Fatalf("execution failure details not stored: %v", payload)
	}
}

func TestProcessJobUpdateFailureIsLogged(t *testing.T) {
	pool, mock, logs := newPoolTest(t)
	mock.ExpectQuery(regexp.QuoteMeta(repository.QueryGetBacktest)).WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "script"}).AddRow(int64(1), "invalid script"))
	mock.ExpectExec(regexp.QuoteMeta(repository.QueryUpdateBacktest)).
		WithArgs(int64(1), string(models.BacktestFailed), sqlmock.AnyArg()).WillReturnError(errors.New("database unavailable"))

	pool.processJob(1)

	if !strings.Contains(logs.String(), "failed to persist backtest result") || !strings.Contains(logs.String(), `"backtest_id":1`) {
		t.Fatalf("persistence failure was not logged: %s", logs)
	}
}

func TestProcessJobDeletedBacktestUpdateIsLogged(t *testing.T) {
	pool, mock, logs := newPoolTest(t)
	mock.ExpectQuery(regexp.QuoteMeta(repository.QueryGetBacktest)).WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "script"}).AddRow(int64(1), "invalid script"))
	mock.ExpectExec(regexp.QuoteMeta(repository.QueryUpdateBacktest)).
		WithArgs(int64(1), string(models.BacktestFailed), sqlmock.AnyArg()).WillReturnResult(sqlmock.NewResult(0, 0))

	pool.processJob(1)

	if !strings.Contains(logs.String(), "failed to persist backtest result") {
		t.Fatal("zero affected rows were treated as a successful update")
	}
}

func TestWorkerContinuesAfterFetchFailure(t *testing.T) {
	pool, mock, _ := newPoolTest(t)
	mock.MatchExpectationsInOrder(false)
	mock.ExpectQuery(regexp.QuoteMeta(repository.QueryGetBacktest)).WithArgs(int64(1)).WillReturnError(errors.New("fetch failed"))
	mock.ExpectQuery(regexp.QuoteMeta(repository.QueryGetBacktest)).WithArgs(int64(2)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "script"}).AddRow(int64(2), "invalid script"))
	mock.ExpectExec(regexp.QuoteMeta(repository.QueryUpdateBacktest)).
		WithArgs(int64(2), string(models.BacktestFailed), sqlmock.AnyArg()).WillReturnResult(sqlmock.NewResult(0, 1))
	pool.SubmitJob(1)
	pool.SubmitJob(2)
	close(pool.jobs)
	pool.Start()
	pool.Start()

	deadline := time.NewTimer(2 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for {
		if mock.ExpectationsWereMet() == nil {
			return
		}
		select {
		case <-tick.C:
		case <-deadline.C:
			t.Fatal("worker did not process the next job")
		}
	}
}

type startedJob struct {
	id      int64
	started chan<- int64
	once    sync.Once
}

func (s *startedJob) String() string { return fmt.Sprintf("job %d", s.id) }

func (s *startedJob) Match(value driver.Value) bool {
	if value != s.id {
		return false
	}
	s.once.Do(func() { s.started <- s.id })
	return true
}

func TestStartRunsTwoWorkersOnce(t *testing.T) {
	pool, mock, _ := newPoolTest(t)
	mock.MatchExpectationsInOrder(false)
	started := make(chan int64, 3)
	for id := int64(1); id <= 3; id++ {
		// Hold the first two jobs in their DB reads so both consumers are observable.
		delay := time.Duration(0)
		if id <= 2 {
			delay = time.Second
		}
		script := fmt.Sprintf("def run(ctx):\n    if len(ctx.state) != 0:\n        fail('shared state')\n    ctx.state['job'] = %d\n", id)
		mock.ExpectQuery(regexp.QuoteMeta(repository.QueryGetBacktest)).
			WithArgs(&startedJob{id: id, started: started}).WillDelayFor(delay).
			WillReturnRows(sqlmock.NewRows([]string{"id", "script"}).AddRow(id, script))
		mock.ExpectExec(regexp.QuoteMeta(repository.QueryUpdateBacktest)).
			WithArgs(id, string(models.BacktestCompleted), sqlmock.AnyArg()).WillReturnResult(sqlmock.NewResult(0, 1))
	}
	pool.SubmitJob(1)
	pool.SubmitJob(2)
	pool.Start()
	pool.Start() // Must not spawn another pair of workers.
	deadline := time.NewTimer(750 * time.Millisecond)
	defer deadline.Stop()
	for range 2 {
		select {
		case <-started:
		case <-deadline.C:
			t.Fatal("two jobs did not start concurrently")
		}
	}
	pool.SubmitJob(3)
	close(pool.jobs)
	select {
	case <-started:
		t.Fatal("Start spawned more than two workers")
	case <-time.After(100 * time.Millisecond):
	}
	finish := time.NewTimer(3 * time.Second)
	defer finish.Stop()
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for mock.ExpectationsWereMet() != nil {
		select {
		case <-tick.C:
		case <-finish.C:
			t.Fatal("workers did not finish all jobs exactly once")
		}
	}
}

func TestStartDoesNotQueryDatabase(t *testing.T) {
	pool, _, _ := newPoolTest(t)
	close(pool.jobs)
	pool.Start()
	pool.Start()
}

func workerExpiry() time.Time {
	location, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		panic(err)
	}
	return time.Date(2026, 1, 27, 0, 0, 0, 0, location)
}

func workerCandleRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"start_time", "timeframe", "open", "high", "low", "close", "volume"})
}

func workerContractRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "underlying_id", "expiry_id", "expiry_date", "strike_price", "option_type", "underlying_symbol", "lot_size"}).
		AddRow(int64(101), int64(7), int64(9), workerExpiry(), int64(2265000), "CALL", "NIFTY", int64(75))
}
