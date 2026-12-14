package user_handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/wamux-dev/wamux/pkg/channel"
	"github.com/wamux-dev/wamux/pkg/cloud/httperr"
	auth_middleware "github.com/wamux-dev/wamux/pkg/middleware"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/polymorfa/hypermeow"
	docmodels "github.com/wamux-dev/wamux/pkg/docmodels"
	user_service "github.com/wamux-dev/wamux/pkg/user/service"
)

// Keep docmodels referenced so the package import is not dropped
// (swag reads Go source, not pre-processed, and needs the alias to be in scope).
var _ = docmodels.Envelope{}

// writeUserWAError maps WhatsApp IQ / context errors to honest HTTP statuses.
// rate-overlimit → 429; IQ/context timeout or cancel → 504; everything else → 500.
func writeUserWAError(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, user_service.ErrAvatarRateLimited):
		ctx.Header("Retry-After", "60")
		ctx.JSON(http.StatusTooManyRequests, gin.H{
			"error": "avatar rate limit exceeded; retry shortly",
			"code":  "AVATAR_RATE_LIMITED",
		})
	case errors.Is(err, whatsmeow.ErrIQRateOverLimit):
		ctx.JSON(http.StatusTooManyRequests, gin.H{"error": err.Error()})
	case errors.Is(err, whatsmeow.ErrIQTimedOut),
		errors.Is(err, context.DeadlineExceeded),
		errors.Is(err, context.Canceled):
		ctx.JSON(http.StatusGatewayTimeout, gin.H{"error": err.Error()})
	default:
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}

type UserHandler interface {
	GetUser(ctx *gin.Context)
	CheckUser(ctx *gin.Context)
	GetAvatar(ctx *gin.Context)
	GetAvatars(ctx *gin.Context)
	GetContacts(ctx *gin.Context)
	SaveContact(ctx *gin.Context)
	GetPrivacy(ctx *gin.Context)
	SetPrivacy(ctx *gin.Context)
	BlockContact(ctx *gin.Context)
	UnblockContact(ctx *gin.Context)
	GetBlockList(ctx *gin.Context)
	SetProfilePicture(ctx *gin.Context)
	SetProfileName(ctx *gin.Context)
	SetProfileStatus(ctx *gin.Context)
	ResolveLid(ctx *gin.Context)
}

type userHandler struct {
	userService user_service.UserService
}

// bindCheckUser binds a CheckUserStruct whose `number` may be a single
// string or an array. The JID middleware normalizes `number` to a JID
// string, so a plain []string bind fails for the common single-number
// call shape (reproduced live on /user/info).
func bindCheckUser(ctx *gin.Context) (*user_service.CheckUserStruct, error) {
	raw, err := ctx.GetRawData()
	if err != nil {
		return nil, err
	}
	var probe struct {
		Number    json.RawMessage `json:"number"`
		FormatJid *bool           `json:"formatJid,omitempty"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return nil, err
	}
	data := &user_service.CheckUserStruct{FormatJid: probe.FormatJid}
	trimmed := bytes.TrimSpace(probe.Number)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		if err := json.Unmarshal(trimmed, &data.Number); err != nil {
			return nil, err
		}
	} else if len(trimmed) > 0 {
		var single string
		if err := json.Unmarshal(trimmed, &single); err != nil {
			return nil, err
		}
		if single != "" {
			data.Number = []string{single}
		}
	}
	return data, nil
}

// Get a user
// @Summary Get a user
// @Description Get a user
// @Tags User
// @Accept json
// @Produce json
// @Param message body user_service.CheckUserStruct true "User data"
// @Success 200 {object} docmodels.Envelope{data=docmodels.UserCollection} "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 429 {object} docmodels.ErrorResponse "WhatsApp rate limit"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Failure 504 {object} docmodels.ErrorResponse "WhatsApp query timeout"
// @Router /user/info [post]
func (u *userHandler) GetUser(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}

	data, err := bindCheckUser(ctx)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if len(data.Number) < 1 {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "phone number is required"})
		return
	}

	uc, err := u.userService.GetUser(ctx.Request.Context(), data, instance)
	if err != nil {
		writeUserWAError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": uc})
}

// Check a user
// @Summary Check a user
// @Description Check a user
// @Tags User
// @Accept json
// @Produce json
// @Param message body user_service.CheckUserStruct true "User data"
// @Success 200 {object} docmodels.Envelope{data=docmodels.CheckUserCollection} "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /user/check [post]
func (u *userHandler) CheckUser(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}

	data, err := bindCheckUser(ctx)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if len(data.Number) < 1 {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "phone number is required"})
		return
	}

	if !instance.IsPaired() {
		ctx.JSON(http.StatusConflict, gin.H{"error": "instance is not paired with WhatsApp"})
		return
	}

	uc, err := u.userService.CheckUser(ctx.Request.Context(), data, instance)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": uc})
}

// Get a user's avatar
// @Summary Get a user's avatar
// @Description Get a user's avatar
// @Tags User
// @Accept json
// @Produce json
// @Param message body user_service.GetAvatarStruct true "Avatar data"
// @Success 200 {object} docmodels.Envelope{data=docmodels.Avatar} "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 429 {object} docmodels.ErrorResponse "WhatsApp rate limit"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Failure 504 {object} docmodels.ErrorResponse "WhatsApp query timeout"
// @Router /user/avatar [post]
func (u *userHandler) GetAvatar(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}

	data := &user_service.GetAvatarStruct{}
	err := ctx.ShouldBindBodyWithJSON(data)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if len(data.Number) < 1 {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "phone number is required"})
		return
	}

	if data.Number == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "phone number is required"})
		return
	}

	pic, err := u.userService.GetAvatar(ctx.Request.Context(), data, instance)
	if err != nil {
		writeUserWAError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": pic})
}

// bindGetAvatars binds a GetAvatarsStruct whose `number` may be a single
// string or an array (same shape as /user/info and /user/check).
func bindGetAvatars(ctx *gin.Context) (*user_service.GetAvatarsStruct, error) {
	raw, err := ctx.GetRawData()
	if err != nil {
		return nil, err
	}
	var probe struct {
		Number  json.RawMessage `json:"number"`
		Preview bool            `json:"preview"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return nil, err
	}
	data := &user_service.GetAvatarsStruct{Preview: probe.Preview}
	trimmed := bytes.TrimSpace(probe.Number)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		if err := json.Unmarshal(trimmed, &data.Number); err != nil {
			return nil, err
		}
	} else if len(trimmed) > 0 {
		var single string
		if err := json.Unmarshal(trimmed, &single); err != nil {
			return nil, err
		}
		if single != "" {
			data.Number = []string{single}
		}
	}
	return data, nil
}

// Get avatars for many users at once
// @Summary Get avatars for many users at once
// @Description Batch profile pictures: one result per input number, in input order. Empty url with no error means no picture (not set, hidden, cached miss, or newsletter); a tagged error (rate_limited, timeout, error) means not fetched; malformed numbers are rejected up front by JID validation (400) like every /user route and must not be cached as missing. The limiter is charged once per unique uncached JID.
// @Tags User
// @Accept json
// @Produce json
// @Param message body user_service.GetAvatarsStruct true "Avatar data"
// @Success 200 {object} docmodels.Envelope{data=[]docmodels.AvatarBatchResult} "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 429 {object} docmodels.ErrorResponse "WhatsApp rate limit"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Failure 504 {object} docmodels.ErrorResponse "WhatsApp query timeout"
// @Router /user/avatars [post]
func (u *userHandler) GetAvatars(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}

	data, err := bindGetAvatars(ctx)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if len(data.Number) == 0 {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "phone numbers are required"})
		return
	}
	if len(data.Number) > user_service.MaxAvatarBatch {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "at most 100 numbers per request"})
		return
	}

	results, err := u.userService.GetAvatars(ctx.Request.Context(), data, instance)
	if err != nil {
		writeUserWAError(ctx, err)
		return
	}
	if results == nil {
		results = []user_service.AvatarResult{}
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": results})
}

// Get a user's contacts
// @Summary Get a user's contacts
// @Description Get a user's contacts
// @Tags User
// @Accept json
// @Produce json
// @Success 200 {object} docmodels.Envelope{data=[]docmodels.Contact} "success"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /user/contacts [get]
func (u *userHandler) GetContacts(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}

	if !instance.IsPaired() {
		ctx.JSON(http.StatusConflict, gin.H{"error": "instance is not paired with WhatsApp"})
		return
	}

	contacts, err := u.userService.GetContacts(instance)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": contacts})
}

// Get a user's privacy settings
// @Summary Get a user's privacy settings
// @Description Get a user's privacy settings
// @Tags User
// @Accept json
// @Produce json
// @Success 200 {object} docmodels.Envelope{data=docmodels.Privacy} "success"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /user/privacy [get]
func (u *userHandler) GetPrivacy(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}

	if !instance.IsPaired() {
		ctx.JSON(http.StatusConflict, gin.H{"error": "instance is not paired with WhatsApp"})
		return
	}

	privacy, err := u.userService.GetPrivacy(instance)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": privacy})
}

// Set a user's privacy settings
// @Summary Set a user's privacy settings
// @Description Set a user's privacy settings
// @Tags User
// @Accept json
// @Produce json
// @Param message body user_service.PrivacyStruct true "Privacy data"
// @Success 200 {object} docmodels.Envelope{data=docmodels.Privacy} "success"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /user/privacy [post]
func (u *userHandler) SetPrivacy(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}

	data := &user_service.PrivacyStruct{}
	err := ctx.ShouldBindBodyWithJSON(data)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if data.CallAdd == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "call add is required"})
		return
	}

	if data.GroupAdd == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "group add is required"})
		return
	}

	if data.LastSeen == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "last seen is required"})
		return
	}

	if data.Online == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "online is required"})
		return
	}

	if data.Profile == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "profile is required"})
		return
	}

	if data.ReadReceipts == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "read receipts is required"})
		return
	}

	if data.Status == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "status is required"})
		return
	}

	privacy, err := u.userService.SetPrivacy(data, instance)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": privacy})
}

// Block a contact
// @Summary Block a contact
// @Description Block a contact
// @Tags User
// @Accept json
// @Produce json
// @Param message body user_service.BlockStruct true "Block data"
// @Success 200 {object} docmodels.Envelope{data=docmodels.Blocklist} "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /user/block [post]
func (u *userHandler) BlockContact(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}

	data := &user_service.BlockStruct{}
	err := ctx.ShouldBindBodyWithJSON(data)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if len(data.Number) < 1 {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "phone number is required"})
		return
	}

	if data.Number == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "phone number is required"})
		return
	}

	resp, err := u.userService.BlockContact(data, instance)
	if err != nil {
		if !httperr.Write(ctx, err) {
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		}
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": resp})
}

// Unblock a contact
// @Summary Unblock a contact
// @Description Unblock a contact
// @Tags User
// @Accept json
// @Produce json
// @Param message body user_service.BlockStruct true "Block data"
// @Success 200 {object} docmodels.Envelope{data=docmodels.Blocklist} "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /user/unblock [post]
func (u *userHandler) UnblockContact(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}

	data := &user_service.BlockStruct{}
	err := ctx.ShouldBindBodyWithJSON(data)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if len(data.Number) < 1 {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "phone number is required"})
		return
	}

	if data.Number == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "phone number is required"})
		return
	}

	resp, err := u.userService.UnlockContact(data, instance)
	if err != nil {
		if !httperr.Write(ctx, err) {
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		}
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": resp})
}

// Get a user's block list
// @Summary Get a user's block list
// @Description Get a user's block list
// @Tags User
// @Accept json
// @Produce json
// @Success 200 {object} docmodels.Envelope{data=docmodels.Blocklist} "success"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /user/blocklist [get]
func (u *userHandler) GetBlockList(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}

	// A Cloud number has no WhatsApp Web pairing; its block list comes from Meta.
	if !instance.IsPaired() && channel.Normalize(instance.Integration) != channel.KindCloud {
		ctx.JSON(http.StatusConflict, gin.H{"error": "instance is not paired with WhatsApp"})
		return
	}

	resp, err := u.userService.GetBlockList(instance)
	if err != nil {
		if !httperr.Write(ctx, err) {
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		}
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": resp})
}

// Set a user's profile picture
// @Summary Set a user's profile picture
// @Description Set a user's profile picture
// @Tags User
// @Accept json
// @Produce json
// @Param message body user_service.SetProfilePictureStruct true "Profile picture data"
// @Success 200 {object} docmodels.Envelope{data=docmodels.ProfilePicture} "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /user/profilePicture [post]
func (u *userHandler) SetProfilePicture(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}

	data := &user_service.SetProfilePictureStruct{}
	err := ctx.ShouldBindBodyWithJSON(data)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if data.Image == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "image is required"})
		return
	}

	resp, err := u.userService.SetProfilePicture(data, instance)
	if err != nil {
		if !httperr.Write(ctx, err) {
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		}
		return
	}

	if !resp {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "failed to set profile picture"})
		return
	}

	responseData := gin.H{"image": data.Image}

	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": responseData})
}

// Set a user's profile name
// @Summary Set a user's profile name
// @Description Set a user's profile name
// @Tags User
// @Accept json
// @Produce json
// @Param message body user_service.SetProfileNameStruct true "Profile name data"
// @Success 200 {object} docmodels.Envelope{data=docmodels.ProfileName} "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /user/profileName [post]
func (u *userHandler) SetProfileName(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}

	data := &user_service.SetProfileNameStruct{}
	err := ctx.ShouldBindBodyWithJSON(data)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if data.Name == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}

	resp, err := u.userService.SetProfileName(data, instance)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	if !resp {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "failed to set profile picture"})
		return
	}

	responseData := gin.H{"name": data.Name}

	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": responseData})
}

// Set a user's profile status
// @Summary Set a user's profile status
// @Description Set a user's profile status
// @Tags User
// @Accept json
// @Produce json
// @Param message body user_service.SetProfileStatusStruct true "Profile status data"
// @Success 200 {object} docmodels.Envelope{data=docmodels.ProfileStatus} "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /user/profileStatus [post]
func (u *userHandler) SetProfileStatus(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}

	data := &user_service.SetProfileStatusStruct{}
	err := ctx.ShouldBindBodyWithJSON(data)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if data.Status == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}

	resp, err := u.userService.SetProfileStatus(data, instance)
	if err != nil {
		if !httperr.Write(ctx, err) {
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		}
		return
	}

	if !resp {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "failed to set profile picture"})
		return
	}

	responseData := gin.H{"status": data.Status}

	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": responseData})
}

// Resolve the phone number behind a LID
// @Summary Resolve the phone number behind a LID
// @Description Resolve the phone number behind a LID
// @Tags User
// @Accept json
// @Produce json
// @Param message body user_service.ResolveLidStruct true "Lid data"
// @Success 200 {object} docmodels.Envelope{data=docmodels.ResolveLid} "success"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /user/lid [post]
func (u *userHandler) ResolveLid(ctx *gin.Context) {
	instance, ok := auth_middleware.Instance(ctx)
	if !ok {
		return
	}

	data := &user_service.ResolveLidStruct{}
	err := ctx.ShouldBindBodyWithJSON(data)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if data.Lid == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "lid is required"})
		return
	}

	resp, err := u.userService.ResolveLid(data, instance)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": resp})
}

func NewUserHandler(
	userService user_service.UserService,
) UserHandler {
	return &userHandler{
		userService: userService,
	}
}
