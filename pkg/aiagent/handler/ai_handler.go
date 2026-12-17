package aiagent_handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	aiagent_model "github.com/wamux-dev/wamux/pkg/aiagent/model"
	aiagent_service "github.com/wamux-dev/wamux/pkg/aiagent/service"
	docmodels "github.com/wamux-dev/wamux/pkg/docmodels"
	logger_wrapper "github.com/wamux-dev/wamux/pkg/logger"
	auth_middleware "github.com/wamux-dev/wamux/pkg/middleware"
)

// Keep docmodels referenced so the import is not dropped: swag reads the Go
// source (not pre-processed) and needs the alias to be in scope.
var _ = docmodels.Envelope{}

type AIHandler interface {
	CreateConfig(ctx *gin.Context)
	GetConfig(ctx *gin.Context)
	UpdateConfig(ctx *gin.Context)
	DeleteConfig(ctx *gin.Context)
	ListSessions(ctx *gin.Context)
	DeleteSession(ctx *gin.Context)
}

type aiHandler struct {
	service       aiagent_service.AIService
	loggerWrapper *logger_wrapper.LoggerManager
}

func NewAIHandler(service aiagent_service.AIService, loggerWrapper *logger_wrapper.LoggerManager) AIHandler {
	return &aiHandler{service: service, loggerWrapper: loggerWrapper}
}

func (h *aiHandler) fail(ctx *gin.Context, instanceID string, err error, action string) {
	if errors.Is(err, aiagent_service.ErrConfigExists) {
		ctx.JSON(http.StatusConflict, gin.H{"error": "ai config already exists for this instance", "code": "AI_CONFIG_EXISTS"})
		return
	}
	if errors.Is(err, aiagent_service.ErrConfigNotFound) {
		ctx.JSON(http.StatusNotFound, gin.H{"error": "ai config not found"})
		return
	}
	// Validation errors are client errors, not server faults.
	if isValidationError(err) {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	h.loggerWrapper.GetLogger(instanceID).LogError("[%s] ai: %s: %v", instanceID, action, err)
	ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
}

func isValidationError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	for _, prefix := range []string{
		"unsupported provider", "baseUrl must be", "model is required",
		"apiKey is required",
	} {
		if len(msg) >= len(prefix) && msg[:len(prefix)] == prefix {
			return true
		}
	}
	return false
}

// CreateConfig godoc
// @Summary Create the instance's AI agent configuration
// @Tags AI Agent
// @Accept json
// @Produce json
// @Param data body aiagent_model.AIConfigRequest true "AI agent configuration"
// @Success 201 {object} aiagent_model.AIConfigResponse "Created"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 409 {object} docmodels.ErrorResponse "Config already exists for this instance"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /ai [post]
func (h *aiHandler) CreateConfig(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}
	var data aiagent_model.AIConfigRequest
	if err := ctx.ShouldBindBodyWithJSON(&data); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	resp, err := h.service.CreateConfig(instance.Id, &data)
	if err != nil {
		h.fail(ctx, instance.Id, err, "create config")
		return
	}
	ctx.JSON(http.StatusCreated, resp)
}

// GetConfig godoc
// @Summary Get the instance's AI agent configuration
// @Tags AI Agent
// @Produce json
// @Success 200 {object} aiagent_model.AIConfigResponse "OK"
// @Failure 404 {object} docmodels.ErrorResponse "Not found"
// @Router /ai [get]
func (h *aiHandler) GetConfig(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}
	resp, err := h.service.GetConfig(instance.Id)
	if err != nil {
		h.fail(ctx, instance.Id, err, "get config")
		return
	}
	ctx.JSON(http.StatusOK, resp)
}

// UpdateConfig godoc
// @Summary Update the instance's AI agent configuration
// @Tags AI Agent
// @Accept json
// @Produce json
// @Param id path string true "Config ID"
// @Param data body aiagent_model.AIConfigRequest true "Fields to update"
// @Success 200 {object} aiagent_model.AIConfigResponse "OK"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 404 {object} docmodels.ErrorResponse "Not found"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /ai/{id} [put]
func (h *aiHandler) UpdateConfig(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}
	var data aiagent_model.AIConfigRequest
	if err := ctx.ShouldBindBodyWithJSON(&data); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	resp, err := h.service.UpdateConfig(instance.Id, ctx.Param("id"), &data)
	if err != nil {
		h.fail(ctx, instance.Id, err, "update config")
		return
	}
	ctx.JSON(http.StatusOK, resp)
}

// DeleteConfig godoc
// @Summary Delete the instance's AI agent configuration and sessions
// @Tags AI Agent
// @Produce json
// @Param id path string true "Config ID"
// @Success 200 {object} docmodels.Envelope "Deleted"
// @Failure 404 {object} docmodels.ErrorResponse "Not found"
// @Router /ai/{id} [delete]
func (h *aiHandler) DeleteConfig(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}
	if err := h.service.DeleteConfig(instance.Id, ctx.Param("id")); err != nil {
		h.fail(ctx, instance.Id, err, "delete config")
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "success"})
}

// ListSessions godoc
// @Summary List the instance's AI agent sessions
// @Tags AI Agent
// @Produce json
// @Success 200 {array} aiagent_model.AISession "OK"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /ai/sessions [get]
func (h *aiHandler) ListSessions(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}
	sessions, err := h.service.ListSessions(instance.Id)
	if err != nil {
		h.fail(ctx, instance.Id, err, "list sessions")
		return
	}
	if sessions == nil {
		sessions = []aiagent_model.AISession{}
	}
	ctx.JSON(http.StatusOK, sessions)
}

// DeleteSession godoc
// @Summary Delete one AI agent conversation session
// @Tags AI Agent
// @Produce json
// @Param id path string true "Session ID"
// @Success 200 {object} docmodels.Envelope "Deleted"
// @Router /ai/sessions/{id} [delete]
func (h *aiHandler) DeleteSession(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}
	if err := h.service.DeleteSession(instance.Id, ctx.Param("id")); err != nil {
		h.fail(ctx, instance.Id, err, "delete session")
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "success"})
}
