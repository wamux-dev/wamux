package chatwoot_handler

import (
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	chatwoot_model "github.com/wamux-dev/wamux/pkg/chatwoot/model"
	chatwoot_service "github.com/wamux-dev/wamux/pkg/chatwoot/service"
	docmodels "github.com/wamux-dev/wamux/pkg/docmodels"
	logger_wrapper "github.com/wamux-dev/wamux/pkg/logger"
	auth_middleware "github.com/wamux-dev/wamux/pkg/middleware"
)

// Keep docmodels referenced so the import is not dropped: swag reads the Go
// source (not pre-processed) and needs the alias to be in scope.
var _ = docmodels.Envelope{}

type ChatwootHandler interface {
	CreateConfig(ctx *gin.Context)
	GetConfig(ctx *gin.Context)
	UpdateConfig(ctx *gin.Context)
	DeleteConfig(ctx *gin.Context)
	ListSessions(ctx *gin.Context)
	DeleteSession(ctx *gin.Context)
	HandleWebhook(ctx *gin.Context)
}

type chatwootHandler struct {
	service       chatwoot_service.ChatwootService
	loggerWrapper *logger_wrapper.LoggerManager
}

func NewChatwootHandler(service chatwoot_service.ChatwootService, loggerWrapper *logger_wrapper.LoggerManager) ChatwootHandler {
	return &chatwootHandler{service: service, loggerWrapper: loggerWrapper}
}

func (h *chatwootHandler) fail(ctx *gin.Context, instanceID string, err error, logMsg string) {
	if errors.Is(err, chatwoot_service.ErrConfigExists) {
		ctx.JSON(http.StatusConflict, gin.H{"error": "chatwoot config already exists for this instance", "code": "CHATWOOT_CONFIG_EXISTS"})
		return
	}
	if errors.Is(err, chatwoot_service.ErrConfigNotFound) {
		ctx.JSON(http.StatusNotFound, gin.H{"error": "chatwoot config not found"})
		return
	}
	h.loggerWrapper.GetLogger(instanceID).LogError("[%s] chatwoot: %s: %v", instanceID, logMsg, err)
	ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
}

// CreateConfig godoc
// @Summary Create a Chatwoot configuration for the instance
// @Tags Chatwoot
// @Accept json
// @Produce json
// @Param data body chatwoot_model.ConfigRequest true "Chatwoot configuration"
// @Success 201 {object} chatwoot_model.ConfigResponse "Created"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 409 {object} docmodels.ErrorResponse "Config already exists for this instance"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /chatwoot [post]
func (h *chatwootHandler) CreateConfig(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}
	var data chatwoot_model.ConfigRequest
	if err := ctx.ShouldBindBodyWithJSON(&data); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if data.BaseURL == "" || data.AccountID == 0 || data.Token == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "baseUrl, accountId and token are required"})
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
// @Summary Get the instance's Chatwoot configuration
// @Tags Chatwoot
// @Produce json
// @Success 200 {object} chatwoot_model.ConfigResponse "OK"
// @Failure 404 {object} docmodels.ErrorResponse "Not found"
// @Router /chatwoot [get]
func (h *chatwootHandler) GetConfig(ctx *gin.Context) {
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
// @Summary Update the instance's Chatwoot configuration
// @Tags Chatwoot
// @Accept json
// @Produce json
// @Param id path string true "Config ID"
// @Param data body chatwoot_model.ConfigRequest true "Chatwoot configuration"
// @Success 200 {object} chatwoot_model.ConfigResponse "OK"
// @Failure 404 {object} docmodels.ErrorResponse "Not found"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /chatwoot/{id} [put]
func (h *chatwootHandler) UpdateConfig(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}
	var data chatwoot_model.ConfigRequest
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
// @Summary Delete the instance's Chatwoot configuration
// @Tags Chatwoot
// @Param id path string true "Config ID"
// @Success 200 {object} docmodels.Envelope "Deleted"
// @Failure 404 {object} docmodels.ErrorResponse "Not found"
// @Router /chatwoot/{id} [delete]
func (h *chatwootHandler) DeleteConfig(ctx *gin.Context) {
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
// @Summary List Chatwoot conversation mappings for the instance
// @Tags Chatwoot
// @Produce json
// @Success 200 {array} chatwoot_model.ChatwootSession "OK"
// @Router /chatwoot/sessions [get]
func (h *chatwootHandler) ListSessions(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}
	sessions, err := h.service.ListSessions(instance.Id)
	if err != nil {
		h.fail(ctx, instance.Id, err, "list sessions")
		return
	}
	ctx.JSON(http.StatusOK, sessions)
}

// DeleteSession godoc
// @Summary Delete a Chatwoot conversation mapping
// @Tags Chatwoot
// @Param id path string true "Session ID"
// @Success 200 {object} docmodels.Envelope "Deleted"
// @Failure 404 {object} docmodels.ErrorResponse "Not found"
// @Router /chatwoot/sessions/{id} [delete]
func (h *chatwootHandler) DeleteSession(ctx *gin.Context) {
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

// HandleWebhook godoc
// @Summary Chatwoot webhook receiver (agent replies → WhatsApp)
// @Description Verified by the config's webhook secret (X-Chatwoot-Signature). No instance apikey.
// @Tags Chatwoot
// @Accept json
// @Produce json
// @Param instanceId path string true "Instance ID"
// @Param signature header string false "X-Chatwoot-Signature"
// @Param timestamp header string false "X-Chatwoot-Timestamp"
// @Success 200 {object} docmodels.Envelope "Accepted"
// @Failure 401 {object} docmodels.ErrorResponse "Bad signature"
// @Failure 503 {object} docmodels.ErrorResponse "Not configured"
// @Router /chatwoot/webhook/{instanceId} [post]
func (h *chatwootHandler) HandleWebhook(ctx *gin.Context) {
	instanceID := ctx.Param("instanceId")
	payload, err := io.ReadAll(io.LimitReader(ctx.Request.Body, 1<<20))
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	err = h.service.HandleWebhook(ctx.Request.Context(), instanceID, payload,
		ctx.GetHeader("X-Chatwoot-Signature"), ctx.GetHeader("X-Chatwoot-Timestamp"))
	switch {
	case errors.Is(err, chatwoot_service.ErrWebhookNotConfigured):
		ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "chatwoot webhook not configured"})
	case errors.Is(err, chatwoot_service.ErrWebhookBadSignature):
		ctx.JSON(http.StatusUnauthorized, gin.H{"error": "invalid signature"})
	case errors.Is(err, chatwoot_service.ErrWebhookStale):
		ctx.JSON(http.StatusUnauthorized, gin.H{"error": "stale or replayed webhook"})
	case err != nil:
		h.loggerWrapper.GetLogger(instanceID).LogError("[%s] chatwoot webhook: %v", instanceID, err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	default:
		ctx.JSON(http.StatusOK, gin.H{"message": "success"})
	}
}
