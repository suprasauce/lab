package controller

import (
	"log/slog"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"optionsbacktest/repository"
	"optionsbacktest/worker"
)

const labInstructions = `Lab backtests Starlark strategies on stored data. Call get_examples() for strategy IDs and get_examples(id="nifty_monthly_short_strangle_45dte_to_21dte") for a complete script. Check get_available_instruments before choosing symbols and dates. Coverage can have gaps.

Define run(ctx) and a callback accepting ctx. No imports or load(). Globals are frozen. Use ctx.state (a mutable dict) for persistent data.
In run(ctx), call simulate(start_date, end_date, on_candle=trade) with inclusive YYYY-MM-DD strings and the callback function itself. Each call runs synchronously with fresh positions. Clear ctx.state between independent runs.
Outside simulations, get_expiries(underlying, start, end, expiry_type="") lists stored expiries by date. date.add(date, days) shifts calendar dates.

Callbacks run once per tick (one minute, 09:15 through 15:29 IST) on trading days, including ticks with missing candles. Read ctx.tick_date (YYYY-MM-DD) and ctx.tick_time (HH:MM). Use these APIs only in callbacks:
- chart.get_candles(tradingsymbol, days) returns a list of one-minute candles oldest first, through the current tick. Required days is 1 to 30 calendar days including today (IST). Gaps are skipped. The list can be empty. Each candle exposes its opening instant in IST as timestamp (RFC3339), date (YYYY-MM-DD) and time_open (HH:MM). Prices open, high, low and close are in rupees. For a current fill check bars and bars[-1].time_open == ctx.tick_time with days=1. For longer lookbacks also check bars[-1].date == ctx.tick_date. Only open is known at the minute's start. Compute indicators in Starlark from completed candles.
- get_expiry(underlying, expiry_type, offset) returns an expiry or None. Offset 0 selects the nearest expiry on or after today. WEEKLY includes MONTHLY. Use expiry.date and expiry.get_dte(ctx.tick_date).
- option_chain(underlying, expiry.date, option_type, filter) returns a symbol or None. Use "CE" or "PE" with filter("offset", n) for signed strike steps from ATM or filter("delta", value) for absolute delta (0.10 to 1). Only delta accepts optional tolerance. Unfetched chains raise errors. Check each selected symbol's candle separately.
- place_trade(tradingsymbol, quantity, price) fills immediately at the supplied rupee price. Use signed integer units (positive buy, negative sell). For options multiply lots by get_lot_size(tradingsymbol).
- get_positions(tradingsymbol) returns [] or one snapshot in a list, even after closing. Fields include quantity, status, average_price and realized_pnl. Close with -position.quantity when nonzero. Lab never auto-closes positions.`

// NewMCPHandler creates the server and registers its tools over Streamable HTTP.
func NewMCPHandler(repo *repository.Repository, pool *worker.WorkerPool, userID int64, logger *slog.Logger) http.Handler {
	server := mcp.NewServer(&mcp.Implementation{Name: "lab", Version: "0.1.0"}, &mcp.ServerOptions{
		Instructions: labInstructions,
	})
	registerSubmitBacktest(server, repo, pool, userID, logger)
	registerGetExamples(server)
	registerGetAvailableInstruments(server, repo, logger)
	registerGetBacktestStatus(server, repo, userID, logger)
	registerGetBacktestScript(server, repo, userID, logger)
	registerQueryBacktestResults(server, repo, userID, logger)

	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server
	}, &mcp.StreamableHTTPOptions{Stateless: true})
}
