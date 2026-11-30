package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/gin-gonic/gin"

	"optionsbacktest/controller"
	"optionsbacktest/database"
	"optionsbacktest/logging"
	"optionsbacktest/repository"
	"optionsbacktest/service"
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

	router := gin.New()
	router.Use(gin.Recovery())
	api := router.Group("/api")
	conversations := service.NewConversationService(service.NewAgentClient(os.Getenv("AGENT_BASE_URL")))
	api.POST("/conversations", func(c *gin.Context) { controller.CreateConversation(c, conversations, logger) })
	api.GET("/conversations", func(c *gin.Context) { controller.ListConversations(c, conversations) })
	api.GET("/conversations/:cid", func(c *gin.Context) { controller.GetConversation(c, conversations, logger) })
	api.POST("/conversations/:cid/messages", func(c *gin.Context) { controller.CreateConversationMessage(c, conversations, logger) })
	api.GET("/conversations/:cid/messages/:mid", func(c *gin.Context) { controller.GetConversationMessage(c, conversations, logger) })
	api.GET("/backtests", func(ctx *gin.Context) {
		controller.ListBacktests(ctx, repo, logger)
	})
	api.GET("/backtests/:id", func(ctx *gin.Context) {
		controller.GetBacktest(ctx, repo, logger)
	})
	api.POST("/backtests", func(ctx *gin.Context) {
		controller.CreateBacktest(ctx, repo, pool, logger)
	})

	api.POST("/strategies", func(ctx *gin.Context) {
		controller.CreateStrategy(ctx, repo, logger)
	})
	api.GET("/strategies", func(ctx *gin.Context) {
		controller.ListStrategies(ctx, repo, logger)
	})
	api.PUT("/strategies/:id", func(ctx *gin.Context) {
		controller.UpdateStrategy(ctx, repo, logger)
	})
	api.GET("/templates", func(ctx *gin.Context) {
		controller.ListTemplates(ctx, repo, logger)
	})

	if err := router.Run(":8080"); err != nil {
		logger.Error("HTTP server failed", "error", err)
		return
	}
}
