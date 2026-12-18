package chat_handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	chat_service "github.com/wamux-dev/wamux/pkg/chat/service"
	docmodels "github.com/wamux-dev/wamux/pkg/docmodels"
	auth_middleware "github.com/wamux-dev/wamux/pkg/middleware"
)

var _ = docmodels.Envelope{}

// CreateHistorySyncJob enqueues a background history-sync request.
//
// @Summary Queue a background history-sync job
// @Description Enqueues a history-sync request for one conversation. Jobs run one at a time per instance with a minimum send interval and can be polled, cancelled or resumed.
// @Tags Chat
// @Accept json
// @Produce json
// @Param message body chat_service.HistorySyncRequestStruct true "History sync request"
// @Success 202 {object} docmodels.Envelope{data=chat_service.HistorySyncJob} "queued"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid request"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /chat/history-sync/jobs [post]
func (c *chatHandler) CreateHistorySyncJob(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}
	data := &chat_service.HistorySyncRequestStruct{}
	if err := ctx.ShouldBindBodyWithJSON(data); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if data.MessageInfo == nil && data.Chat == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "messageInfo or chat is required"})
		return
	}
	job, err := c.chatService.CreateHistorySyncJob(data, instance)
	if errors.Is(err, chat_service.ErrInvalidHistorySync) {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "messageInfo.chat or chat is required"})
		return
	}
	if errors.Is(err, chat_service.ErrHistorySyncQueueFull) {
		ctx.JSON(http.StatusTooManyRequests, gin.H{"error": "history sync job queue is full"})
		return
	}
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	ctx.JSON(http.StatusAccepted, gin.H{"message": "success", "data": job})
}

// ListHistorySyncJobs lists the recent background history-sync jobs.
//
// @Summary List background history-sync jobs
// @Description Returns queued, waiting, completed, failed, timed-out and cancelled history-sync jobs for this instance, newest first.
// @Tags Chat
// @Produce json
// @Success 200 {object} docmodels.Envelope{data=[]chat_service.HistorySyncJob} "jobs"
// @Router /chat/history-sync/jobs [get]
func (c *chatHandler) ListHistorySyncJobs(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": c.chatService.ListHistorySyncJobs(instance)})
}

// GetHistorySyncJob returns one background history-sync job.
//
// @Summary Get a background history-sync job
// @Description Returns one job and its progress/outcome.
// @Tags Chat
// @Produce json
// @Param jobId path string true "Job ID"
// @Success 200 {object} docmodels.Envelope{data=chat_service.HistorySyncJob} "job"
// @Failure 404 {object} docmodels.ErrorResponse "Job not found"
// @Router /chat/history-sync/jobs/{jobId} [get]
func (c *chatHandler) GetHistorySyncJob(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}
	job, err := c.chatService.GetHistorySyncJob(ctx.Param("jobId"), instance)
	if errors.Is(err, chat_service.ErrHistorySyncJobNotFound) {
		ctx.JSON(http.StatusNotFound, gin.H{"error": "history sync job not found"})
		return
	}
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": job})
}

// CancelHistorySyncJob cancels a queued or in-flight history-sync job.
//
// @Summary Cancel a background history-sync job
// @Description Cancels a queued, running or waiting job. A later resume requeues it.
// @Tags Chat
// @Produce json
// @Param jobId path string true "Job ID"
// @Success 200 {object} docmodels.Envelope{data=chat_service.HistorySyncJob} "cancelled job"
// @Failure 404 {object} docmodels.ErrorResponse "Job not found"
// @Router /chat/history-sync/jobs/{jobId} [delete]
func (c *chatHandler) CancelHistorySyncJob(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}
	job, err := c.chatService.CancelHistorySyncJob(ctx.Param("jobId"), instance)
	if errors.Is(err, chat_service.ErrHistorySyncJobNotFound) {
		ctx.JSON(http.StatusNotFound, gin.H{"error": "history sync job not found"})
		return
	}
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": job})
}

// ResumeHistorySyncJob requeues a finished or cancelled history-sync job.
//
// @Summary Resume a background history-sync job
// @Description Requeues a cancelled, failed, timed-out or completed job so it is sent again respecting the per-instance rate limit.
// @Tags Chat
// @Produce json
// @Param jobId path string true "Job ID"
// @Success 202 {object} docmodels.Envelope{data=chat_service.HistorySyncJob} "requeued job"
// @Failure 404 {object} docmodels.ErrorResponse "Job not found"
// @Router /chat/history-sync/jobs/{jobId}/resume [post]
func (c *chatHandler) ResumeHistorySyncJob(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}
	job, err := c.chatService.ResumeHistorySyncJob(ctx.Param("jobId"), instance)
	if errors.Is(err, chat_service.ErrHistorySyncJobNotFound) {
		ctx.JSON(http.StatusNotFound, gin.H{"error": "history sync job not found"})
		return
	}
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	ctx.JSON(http.StatusAccepted, gin.H{"message": "success", "data": job})
}
