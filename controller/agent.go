package controller

import (
	"errors"
	"github.com/gin-gonic/gin"
	"log/slog"
	"net/http"
	"optionsbacktest/service"
	"optionsbacktest/validation"
	"strconv"
	"strings"
	"unicode/utf8"
)

func agentUser(ctx *gin.Context) (int64, bool) {
	var headers validation.UserHeaders
	if err := validation.BindAndValidate(ctx, &headers, nil); err != nil {
		ctx.JSON(401, gin.H{"error": "A valid X-User-ID header is required."})
		return 0, false
	}
	return headers.UserID, true
}
func agentFailure(ctx *gin.Context, logger *slog.Logger, err error) {
	var failure *service.AgentError
	if errors.As(err, &failure) {
		ctx.JSON(failure.Status, gin.H{"error": failure.Message})
		return
	}
	logger.ErrorContext(ctx.Request.Context(), "agent request failed", "error", err)
	ctx.JSON(502, gin.H{"error": "Unable to contact the agent service."})
}
func CreateConversation(ctx *gin.Context, s *service.ConversationService, logger *slog.Logger) {
	user, ok := agentUser(ctx)
	if !ok {
		return
	}
	c, err := s.Create(user)
	if err != nil {
		agentFailure(ctx, logger, err)
		return
	}
	ctx.JSON(201, gin.H{"id": c.ID})
}
func ListConversations(ctx *gin.Context, s *service.ConversationService) {
	user, ok := agentUser(ctx)
	if !ok {
		return
	}
	ctx.JSON(200, gin.H{"conversations": s.List(user)})
}
func GetConversation(ctx *gin.Context, s *service.ConversationService, logger *slog.Logger) {
	user, ok := agentUser(ctx)
	if !ok {
		return
	}
	c, err := s.Get(user, ctx.Param("cid"))
	if err != nil {
		agentFailure(ctx, logger, err)
		return
	}
	ctx.JSON(200, c)
}
func CreateConversationMessage(ctx *gin.Context, s *service.ConversationService, logger *slog.Logger) {
	user, ok := agentUser(ctx)
	if !ok {
		return
	}
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, 256<<10)
	var body struct {
		Content string `json:"content"`
	}
	if err := ctx.ShouldBindJSON(&body); err != nil || strings.TrimSpace(body.Content) == "" || utf8.RuneCountInString(body.Content) > 20000 {
		ctx.JSON(400, gin.H{"error": "A non-empty content string is required (maximum 20,000 characters)."})
		return
	}
	message, err := s.Submit(ctx.Request.Context(), user, ctx.Param("cid"), strings.TrimSpace(body.Content))
	if err != nil {
		agentFailure(ctx, logger, err)
		return
	}
	ctx.JSON(202, message)
}
func GetConversationMessage(ctx *gin.Context, s *service.ConversationService, logger *slog.Logger) {
	user, ok := agentUser(ctx)
	if !ok {
		return
	}
	mid, err := strconv.Atoi(ctx.Param("mid"))
	if err != nil {
		ctx.JSON(400, gin.H{"error": "Invalid message ID."})
		return
	}
	message, err := s.Message(ctx.Request.Context(), user, ctx.Param("cid"), mid)
	if err != nil {
		agentFailure(ctx, logger, err)
		return
	}
	ctx.JSON(200, message)
}
