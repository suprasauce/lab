package controller

import (
	"log/slog"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"optionsbacktest/repository"
	"optionsbacktest/worker"
)

// NewMCPHandler creates the server and registers its tools over Streamable HTTP.
func NewMCPHandler(repo *repository.Repository, pool *worker.WorkerPool, userID int64, logger *slog.Logger) http.Handler {
	server := mcp.NewServer(&mcp.Implementation{Name: "lab", Version: "0.1.0"}, nil)
	registerSubmitBacktest(server, repo, pool, userID, logger)
	registerGetDocumentation(server)
	registerGetAvailableInstruments(server, repo, logger)
	registerGetBacktestStatus(server, repo, userID, logger)
	registerGetBacktestScript(server, repo, userID, logger)
	registerQueryBacktestResults(server, repo, userID, logger)

	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server
	}, &mcp.StreamableHTTPOptions{Stateless: true})
}
