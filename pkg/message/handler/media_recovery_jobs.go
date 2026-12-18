package message_handler

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	docmodels "github.com/wamux-dev/wamux/pkg/docmodels"
	message_service "github.com/wamux-dev/wamux/pkg/message/service"
	auth_middleware "github.com/wamux-dev/wamux/pkg/middleware"
)

var _ = docmodels.Envelope{}

// ListMediaRecoveryJobs returns recent per-chat media recovery jobs.
//
// @Summary List recent media recovery jobs
// @Description Returns progress counters for recent per-chat media recovery runs (pending, recovered, unavailable, errors).
// @Tags Message
// @Produce json
// @Success 200 {object} docmodels.Envelope{data=[]message_service.MediaRecoveryJob} "jobs"
// @Router /chat/media-recovery/jobs [get]
func (m *messageHandler) ListMediaRecoveryJobs(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": m.messageService.ListMediaRecoveryJobs(instance)})
}

// StartMediaAudit starts a bounded background audit/recovery pass.
//
// @Summary Start a media recovery audit
// @Description Classifies missing attachments per conversation (recoverable, needs_history_sync, unavailable) and, unless recover=false, recovers the newest missing rows of up to 10 chats (or one specified chat). Poll GET /chat/media-recovery/audit for progress.
// @Tags Message
// @Accept json
// @Produce json
// @Param message body message_service.MediaAuditRequestStruct false "Audit options"
// @Success 200 {object} docmodels.Envelope{data=message_service.MediaAuditState} "audit state"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /chat/media-recovery/audit [post]
func (m *messageHandler) StartMediaAudit(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}
	data := &message_service.MediaAuditRequestStruct{}
	if ctx.Request.ContentLength != 0 {
		if err := ctx.ShouldBindBodyWithJSON(data); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
	}
	state, err := m.messageService.StartMediaAudit(data, instance)
	if err != nil {
		if strings.Contains(err.Error(), "invalid") {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": state})
}

// GetMediaAudit returns the running or last media audit state.
//
// @Summary Get media recovery audit state
// @Description Returns the current/last audit status, classification totals and per-chat progress.
// @Tags Message
// @Produce json
// @Success 200 {object} docmodels.Envelope{data=message_service.MediaAuditState} "audit state"
// @Router /chat/media-recovery/audit [get]
func (m *messageHandler) GetMediaAudit(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}
	state, err := m.messageService.GetMediaAudit(instance)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": state})
}

// CancelMediaAudit asks a running media audit to stop.
//
// @Summary Cancel a media recovery audit
// @Description Cancels a running audit after its current chat; the partial report remains available.
// @Tags Message
// @Produce json
// @Success 200 {object} docmodels.Envelope{data=message_service.MediaAuditState} "audit state"
// @Router /chat/media-recovery/audit/cancel [post]
func (m *messageHandler) CancelMediaAudit(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}
	state, err := m.messageService.CancelMediaAudit(instance)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": state})
}

// ArchiveChatMedia downloads a ZIP archive of a chat's stored media.
//
// @Summary Download conversation media archive
// @Description Streams a ZIP with locally stored attachments plus manifest.json describing stored and missing media states.
// @Tags Message
// @Produce application/zip
// @Param chat query string true "Conversation JID"
// @Success 200 {file} file "ZIP archive"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Router /chat/media-recovery/archive [get]
func (m *messageHandler) ArchiveChatMedia(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}
	chat := strings.TrimSpace(ctx.Query("chat"))
	if chat == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "chat is required"})
		return
	}
	safe := strings.NewReplacer("/", "_", "\\", "_", "@", "_", ":", "_", " ", "_").Replace(chat)
	ctx.Header("Content-Type", "application/zip")
	ctx.Header("Content-Disposition", `attachment; filename="wamux-media-`+safe+`.zip"`)
	_, err := m.messageService.ArchiveChatMedia(chat, instance, ctx.Writer)
	if err != nil && !errors.Is(err, context.Canceled) {
		// Headers may already be sent with a partial stream; aborting is the
		// only safe signal left.
		ctx.Abort()
	}
}
