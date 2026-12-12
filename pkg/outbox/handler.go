package outbox

import (
	"encoding/json"
	"errors"
	"net/http"

	docmodels "github.com/felipeestevanatto/wamux/pkg/docmodels"
	logger_wrapper "github.com/felipeestevanatto/wamux/pkg/logger"
	auth_middleware "github.com/felipeestevanatto/wamux/pkg/middleware"
	send_service "github.com/felipeestevanatto/wamux/pkg/sendMessage/service"
	"github.com/gin-gonic/gin"
)

// Keep docmodels referenced for swag's source parser.
var _ = docmodels.AsyncJob{}

// Handler exposes the async send endpoints. It mirrors the synchronous send
// handlers (same DTOs, same auth instance) but enqueues instead of sending.
type Handler struct {
	svc    *Service
	logger *logger_wrapper.LoggerManager
}

func NewHandler(svc *Service, logger *logger_wrapper.LoggerManager) *Handler {
	return &Handler{svc: svc, logger: logger}
}

func (h *Handler) log(format string, args ...any) {
	if h.logger != nil {
		h.logger.GetLogger("outbox").LogError(format, args...)
	}
}

// CreateText enqueues an async text send.
//
// @Summary Queue an async text message
// @Description Persists the send as an outbox job (202) instead of sending synchronously. Poll GET /send/async/{jobId} for the result.
// @Tags Send Message
// @Accept json
// @Produce json
// @Param message body send_service.TextStruct true "Message data"
// @Success 202 {object} docmodels.Envelope{data=docmodels.AsyncJob} "queued"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /send/async/text [post]
func (h *Handler) CreateText(c *gin.Context) {
	instance, ok := auth_middleware.Instance(c)
	if !ok {
		return
	}
	data := &send_service.TextStruct{}
	if err := c.ShouldBindBodyWithJSON(data); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if data.Number == "" && data.Recipient == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "phone number or recipient is required"})
		return
	}
	if data.Text == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "message body is required"})
		return
	}
	payload, err := json.Marshal(data)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to process request"})
		return
	}
	h.enqueue(c, instance.Id, KindText, payload)
}

// CreateMedia enqueues an async media send (JSON URL form only; multipart
// uploads stay on the synchronous route).
//
// @Summary Queue an async media message
// @Description Persists the send as an outbox job (202). JSON form only: media by URL, same fields as POST /send/media.
// @Tags Send Message
// @Accept json
// @Produce json
// @Param message body send_service.MediaStruct true "Message data"
// @Success 202 {object} docmodels.Envelope{data=docmodels.AsyncJob} "queued"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /send/async/media [post]
func (h *Handler) CreateMedia(c *gin.Context) {
	instance, ok := auth_middleware.Instance(c)
	if !ok {
		return
	}
	if c.ContentType() == "multipart/form-data" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "async media accepts JSON only (media by URL); use POST /send/media for uploads"})
		return
	}
	data := &send_service.MediaStruct{}
	if err := c.ShouldBindBodyWithJSON(data); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if data.Number == "" && data.Recipient == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "phone number or recipient is required"})
		return
	}
	if data.Url == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "media url is required for async sends"})
		return
	}
	payload, err := json.Marshal(data)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to process request"})
		return
	}
	h.enqueue(c, instance.Id, KindMedia, payload)
}

func (h *Handler) enqueue(c *gin.Context, instanceID, kind string, payload []byte) {
	key := c.GetHeader("Idempotency-Key")
	job, duplicate, err := h.svc.Enqueue(c.Request.Context(), instanceID, kind, payload, key)
	if err != nil {
		h.log("enqueue %s job for instance %s: %v", kind, instanceID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to queue message"})
		return
	}
	status := http.StatusAccepted
	if duplicate {
		status = http.StatusOK
	}
	c.JSON(status, gin.H{"message": "success", "data": jobView(job)})
}

// GetJob returns one async job for the authenticated instance.
//
// @Summary Get an async send job
// @Description Returns the job status (queued, sending, sent or failed) and, once sent, the WhatsApp message id.
// @Tags Send Message
// @Produce json
// @Param jobId path string true "Job ID"
// @Success 200 {object} docmodels.Envelope{data=docmodels.AsyncJob} "success"
// @Failure 404 {object} docmodels.ErrorResponse "Job not found"
// @Router /send/async/{jobId} [get]
func (h *Handler) GetJob(c *gin.Context) {
	instance, ok := auth_middleware.Instance(c)
	if !ok {
		return
	}
	job, err := h.svc.GetJob(c.Request.Context(), instance.Id, c.Param("jobId"))
	if errors.Is(err, ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "job not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load job"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "success", "data": jobView(job)})
}

func jobView(job *Job) gin.H {
	view := gin.H{
		"jobId":     job.ID,
		"status":    job.Status,
		"kind":      job.Kind,
		"attempts":  job.Attempts,
		"createdAt": job.CreatedAt,
		"updatedAt": job.UpdatedAt,
	}
	if job.ResultMessageID != "" {
		view["messageId"] = job.ResultMessageID
	}
	if job.LastError != "" {
		view["error"] = job.LastError
	}
	if job.NextAttemptAt != nil {
		view["nextAttemptAt"] = job.NextAttemptAt
	}
	return view
}
