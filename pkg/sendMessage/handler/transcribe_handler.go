package send_handler

import (
	"errors"
	"net/http"

	docmodels "github.com/felipeestevanatto/wamux/pkg/docmodels"
	auth_middleware "github.com/felipeestevanatto/wamux/pkg/middleware"
	send_service "github.com/felipeestevanatto/wamux/pkg/sendMessage/service"
	"github.com/gin-gonic/gin"
)

// Keep docmodels referenced for swag's source parser.
var _ = docmodels.Transcription{}

// Transcribe audio to text via the configured OpenAI-compatible endpoint.
//
// @Summary Transcribe audio to text
// @Description Sends audio (by URL or base64) to the configured transcription API (OPENAI_BASE_URL, default api.openai.com) and returns the plain text. Requires OPENAI_API_KEY; not tied to a WhatsApp channel.
// @Tags Send Message
// @Accept json
// @Produce json
// @Param message body send_service.TranscribeStruct true "Message data"
// @Success 200 {object} docmodels.Envelope{data=docmodels.Transcription} "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 502 {object} docmodels.ErrorResponse "Upstream transcription failed"
// @Failure 503 {object} docmodels.ErrorResponse "Transcription not configured"
// @Router /send/transcribe [post]
func (s *sendHandler) TranscribeAudio(ctx *gin.Context) {
	if _, ok := auth_middleware.Instance(ctx); !ok {
		return
	}

	data := &send_service.TranscribeStruct{}
	if err := ctx.ShouldBindBodyWithJSON(data); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if data.Url == "" && data.Base64 == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "url or base64 is required"})
		return
	}

	text, err := s.sendMessageService.TranscribeAudio(data)
	if errors.Is(err, send_service.ErrTranscriptionNotConfigured) {
		ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		ctx.JSON(http.StatusBadGateway, gin.H{"error": "transcription failed: " + err.Error()})
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": gin.H{"text": text}})
}
