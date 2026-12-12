package call_handler

import (
	auth_middleware "github.com/felipeestevanatto/wamux/pkg/middleware"
	"net/http"

	call_service "github.com/felipeestevanatto/wamux/pkg/call/service"
	docmodels "github.com/felipeestevanatto/wamux/pkg/docmodels"
	"github.com/gin-gonic/gin"
)

// Keep docmodels referenced so the import is not dropped: swag reads the Go
// source directly and needs the alias in scope on this file.
var _ = docmodels.Envelope{}

type CallHandler interface {
	RejectCall(ctx *gin.Context)
}

type callHandler struct {
	callService call_service.CallService
}

// Reject call
// @Summary Reject call
// @Description Reject call
// @Tags Call
// @Accept json
// @Produce json
// @Param message body call_service.RejectCallStruct true "Call data"
// @Success 200 {object} docmodels.Envelope "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /call/reject [post]
func (g *callHandler) RejectCall(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}

	data := &call_service.RejectCallStruct{}
	err := ctx.ShouldBindBodyWithJSON(data)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	err = g.callService.RejectCall(data, instance)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "success"})
}

func NewCallHandler(
	callService call_service.CallService,
) CallHandler {
	return &callHandler{
		callService: callService,
	}
}
