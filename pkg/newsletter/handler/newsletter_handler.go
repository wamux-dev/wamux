package newsletter_handler

import (
	auth_middleware "github.com/felipeestevanatto/wamux/pkg/middleware"
	"net/http"

	docmodels "github.com/felipeestevanatto/wamux/pkg/docmodels"
	instance_model "github.com/felipeestevanatto/wamux/pkg/instance/model"
	newsletter_service "github.com/felipeestevanatto/wamux/pkg/newsletter/service"
	"github.com/gin-gonic/gin"
)

// Keep docmodels referenced so the import is not dropped: swag reads the Go
// source (not pre-processed) and needs the alias to be in scope.
var _ = docmodels.Envelope{}

type NewsletterHandler interface {
	CreateNewsletter(ctx *gin.Context)
	ListNewsletter(ctx *gin.Context)
	GetNewsletter(ctx *gin.Context)
	GetNewsletterInvite(ctx *gin.Context)
	SubscribeNewsletter(ctx *gin.Context)
	FollowNewsletter(ctx *gin.Context)
	LeaveNewsletter(ctx *gin.Context)
	MuteNewsletter(ctx *gin.Context)
	UnmuteNewsletter(ctx *gin.Context)
	GetNewsletterMessages(ctx *gin.Context)
}

type newsletterHandler struct {
	newsletterService newsletter_service.NewsletterService
}

// Create newsletter
// @Summary Create newsletter
// @Description Create newsletter
// @Tags Newsletter
// @Accept json
// @Produce json
// @Param message body newsletter_service.CreateNewsletterStruct true "Newsletter data"
// @Success 200 {object} docmodels.Envelope{data=docmodels.Newsletter} "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /newsletter/create [post]
func (n *newsletterHandler) CreateNewsletter(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}

	data := &newsletter_service.CreateNewsletterStruct{}
	err := ctx.ShouldBindBodyWithJSON(data)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if data.Name == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}

	newsletter, err := n.newsletterService.CreateNewsletter(ctx.Request.Context(), data, instance)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": newsletter})
}

// List newsletters
// @Summary List newsletters
// @Description List newsletters
// @Tags Newsletter
// @Accept json
// @Produce json
// @Success 200 {object} docmodels.Envelope{data=[]docmodels.Newsletter} "success"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /newsletter/list [get]
func (n *newsletterHandler) ListNewsletter(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}

	if !instance.IsPaired() {
		ctx.JSON(http.StatusConflict, gin.H{"error": "instance is not paired with WhatsApp"})
		return
	}

	newsletters, err := n.newsletterService.ListNewsletter(ctx.Request.Context(), instance)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": newsletters})
}

// Get newsletter
// @Summary Get newsletter
// @Description Get newsletter
// @Tags Newsletter
// @Accept json
// @Produce json
// @Param message body newsletter_service.GetNewsletterStruct true "Newsletter data"
// @Success 200 {object} docmodels.Envelope{data=docmodels.Newsletter} "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /newsletter/info [post]
func (n *newsletterHandler) GetNewsletter(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}

	data := &newsletter_service.GetNewsletterStruct{}
	err := ctx.ShouldBindBodyWithJSON(data)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if data.JID.String() == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "jid is required"})
		return
	}

	newsletter, err := n.newsletterService.GetNewsletter(ctx.Request.Context(), data, instance)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": newsletter})
}

// Get newsletter invite
// @Summary Get newsletter invite
// @Description Get newsletter invite
// @Tags Newsletter
// @Accept json
// @Produce json
// @Param message body newsletter_service.GetNewsletterInviteStruct true "Newsletter data"
// @Success 200 {object} docmodels.Envelope{data=docmodels.Newsletter} "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /newsletter/link [post]
func (n *newsletterHandler) GetNewsletterInvite(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}

	data := &newsletter_service.GetNewsletterInviteStruct{}
	err := ctx.ShouldBindBodyWithJSON(data)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if data.Key == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "key is required"})
		return
	}

	newsletter, err := n.newsletterService.GetNewsletterInvite(ctx.Request.Context(), data, instance)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": newsletter})
}

// Subscribe newsletter
// @Summary Subscribe newsletter
// @Description Subscribe newsletter
// @Tags Newsletter
// @Accept json
// @Produce json
// @Param message body newsletter_service.GetNewsletterStruct true "Newsletter data"
// @Success 200 {object} docmodels.Envelope "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /newsletter/subscribe [post]
func (n *newsletterHandler) SubscribeNewsletter(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}

	data := &newsletter_service.GetNewsletterStruct{}
	err := ctx.ShouldBindBodyWithJSON(data)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if data.JID.String() == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "jid is required"})
		return
	}

	err = n.newsletterService.SubscribeNewsletter(ctx.Request.Context(), data, instance)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "success"})
}

// runNewsletterAction is the shared bind → validate → call → reply shape of
// the follow/leave/mute/unmute actions.
func (n *newsletterHandler) runNewsletterAction(ctx *gin.Context, action func(data *newsletter_service.GetNewsletterStruct, instance *instance_model.Instance) error) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}

	data := &newsletter_service.GetNewsletterStruct{}
	if err := ctx.ShouldBindBodyWithJSON(data); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if data.JID.String() == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "jid is required"})
		return
	}

	if err := action(data, instance); err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "success"})
}

// Follow a newsletter (channel)
// @Summary Follow newsletter
// @Description Follow (subscribe to) a newsletter channel
// @Tags Newsletter
// @Accept json
// @Produce json
// @Param message body newsletter_service.GetNewsletterStruct true "Newsletter data"
// @Success 200 {object} docmodels.Envelope "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /newsletter/follow [post]
func (n *newsletterHandler) FollowNewsletter(ctx *gin.Context) {
	n.runNewsletterAction(ctx, func(data *newsletter_service.GetNewsletterStruct, instance *instance_model.Instance) error {
		return n.newsletterService.FollowNewsletter(ctx.Request.Context(), data, instance)
	})
}

// Leave a newsletter (channel)
// @Summary Leave newsletter
// @Description Leave (unfollow) a newsletter channel
// @Tags Newsletter
// @Accept json
// @Produce json
// @Param message body newsletter_service.GetNewsletterStruct true "Newsletter data"
// @Success 200 {object} docmodels.Envelope "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /newsletter/leave [post]
func (n *newsletterHandler) LeaveNewsletter(ctx *gin.Context) {
	n.runNewsletterAction(ctx, func(data *newsletter_service.GetNewsletterStruct, instance *instance_model.Instance) error {
		return n.newsletterService.LeaveNewsletter(ctx.Request.Context(), data, instance)
	})
}

// Mute a newsletter (channel)
// @Summary Mute newsletter
// @Description Mute notifications for a newsletter channel
// @Tags Newsletter
// @Accept json
// @Produce json
// @Param message body newsletter_service.GetNewsletterStruct true "Newsletter data"
// @Success 200 {object} docmodels.Envelope "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /newsletter/mute [post]
func (n *newsletterHandler) MuteNewsletter(ctx *gin.Context) {
	n.runNewsletterAction(ctx, func(data *newsletter_service.GetNewsletterStruct, instance *instance_model.Instance) error {
		return n.newsletterService.MuteNewsletter(ctx.Request.Context(), data, instance)
	})
}

// Unmute a newsletter (channel)
// @Summary Unmute newsletter
// @Description Unmute notifications for a newsletter channel
// @Tags Newsletter
// @Accept json
// @Produce json
// @Param message body newsletter_service.GetNewsletterStruct true "Newsletter data"
// @Success 200 {object} docmodels.Envelope "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /newsletter/unmute [post]
func (n *newsletterHandler) UnmuteNewsletter(ctx *gin.Context) {
	n.runNewsletterAction(ctx, func(data *newsletter_service.GetNewsletterStruct, instance *instance_model.Instance) error {
		return n.newsletterService.UnmuteNewsletter(ctx.Request.Context(), data, instance)
	})
}

// Get newsletter messages
// @Summary Get newsletter messages
// @Description Get newsletter messages
// @Tags Newsletter
// @Accept json
// @Produce json
// @Param message body newsletter_service.GetNewsletterMessagesStruct true "Newsletter data"
// @Success 200 {object} docmodels.Envelope{data=[]docmodels.NewsletterMessage} "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /newsletter/messages [post]
func (n *newsletterHandler) GetNewsletterMessages(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}

	data := &newsletter_service.GetNewsletterMessagesStruct{}
	err := ctx.ShouldBindBodyWithJSON(data)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if data.JID.String() == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "jid is required"})
		return
	}

	messages, err := n.newsletterService.GetNewsletterMessages(ctx.Request.Context(), data, instance)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": messages})
}

func NewNewsletterHandler(
	newsletterService newsletter_service.NewsletterService,
) NewsletterHandler {
	return &newsletterHandler{
		newsletterService: newsletterService,
	}
}
