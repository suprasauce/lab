package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"

	"optionsbacktest/controller"
	"optionsbacktest/database"
	"optionsbacktest/logging"
	"optionsbacktest/repository"
	"optionsbacktest/worker"
)

func main() {
	logger := logging.NewLogger(slog.LevelInfo)
	db, err := database.NewPostgres(context.Background())
	if err != nil {
		logger.Error("failed to initialize PostgreSQL", "component", "database")
		os.Exit(1)
	}
	defer func() {
		if err := db.Close(); err != nil {
			logger.Error("failed to close database pool", "component", "database")
		}
	}()

	repo := repository.NewRepository(db, logger)
	pool := worker.NewWorkerPool(repo, logger)
	if err := pool.Start(); err != nil {
		logger.Error("failed to start backtest worker", "error", err)
		return
	}
	mux := http.NewServeMux()
	mux.Handle("/mcp", controller.NewMCPHandler(repo, pool, 1, logger))
	logger.Info("MCP server listening", "address", ":8080", "path", "/mcp")
	if err := http.ListenAndServe(":8080", mux); err != nil {
		logger.Error("MCP server failed", "error", err)
		return
	}
}
