// Package rbac_handler exposes the admin RBAC routes (/rbac/users and
// /rbac/tokens). All routes are mounted behind AuthAdmin.
package rbac_handler

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	docmodels "github.com/wamux-dev/wamux/pkg/docmodels"
	"github.com/wamux-dev/wamux/pkg/rbac"
)

// Keep docmodels referenced for swag (annotations name it in comments).
var _ = docmodels.Envelope{}

type Handler interface {
	ListUsers(ctx *gin.Context)
	CreateUser(ctx *gin.Context)
	UpdateUser(ctx *gin.Context)
	DeleteUser(ctx *gin.Context)
	ListTokens(ctx *gin.Context)
	CreateToken(ctx *gin.Context)
	RevokeToken(ctx *gin.Context)
	Login(ctx *gin.Context)
}

type handler struct {
	svc *rbac.Service
}

func NewHandler(svc *rbac.Service) Handler { return &handler{svc: svc} }

type userRequest struct {
	Name     string `json:"name" example:"Alice"`
	Email    string `json:"email" example:"alice@example.com"`
	Role     string `json:"role" example:"operator" enums:"admin,operator,viewer"`
	Password string `json:"password,omitempty" example:"change-me-123"` // optional, min 8 chars, for POST /rbac/login
}

type loginRequest struct {
	Email    string `json:"email" example:"alice@example.com"`
	Password string `json:"password" example:"change-me-123"`
}

type loginResponse struct {
	Token     string         `json:"token"`
	TokenInfo rbac.TokenView `json:"tokenInfo"`
}

type tokenRequest struct {
	UserID      string     `json:"userId"`
	Name        string     `json:"name" example:"ci-integration"`
	InstanceIDs []string   `json:"instanceIds"`
	ExpiresAt   *time.Time `json:"expiresAt,omitempty"`
}

type tokenCreatedResponse struct {
	Token     string         `json:"token"`
	TokenInfo rbac.TokenView `json:"tokenInfo"`
}

func writeRBACError(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, rbac.ErrNotFound):
		ctx.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, rbac.ErrInvalidRole), errors.Is(err, rbac.ErrInvalidInput):
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case strings.Contains(err.Error(), "password must be at least"):
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}

// ListUsers lists RBAC users.
// @Summary List RBAC users
// @Tags RBAC
// @Produce json
// @Success 200 {object} docmodels.Envelope{data=[]rbac.User} "success"
// @Router /rbac/users [get]
func (h *handler) ListUsers(ctx *gin.Context) {
	users, err := h.svc.ListUsers()
	if err != nil {
		writeRBACError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": users})
}

// CreateUser creates an RBAC user.
// @Summary Create RBAC user
// @Tags RBAC
// @Accept json
// @Produce json
// @Param message body userRequest true "User"
// @Success 200 {object} docmodels.Envelope{data=rbac.User} "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid input"
// @Router /rbac/users [post]
func (h *handler) CreateUser(ctx *gin.Context) {
	var req userRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	u, err := h.svc.CreateUserWithPassword(req.Name, req.Email, req.Role, req.Password)
	if err != nil {
		writeRBACError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": u})
}

// UpdateUser updates an RBAC user's name/role.
// @Summary Update RBAC user
// @Tags RBAC
// @Accept json
// @Produce json
// @Param id path string true "User ID"
// @Param message body userRequest true "User"
// @Success 200 {object} docmodels.Envelope{data=rbac.User} "success"
// @Failure 404 {object} docmodels.ErrorResponse "Not found"
// @Router /rbac/users/{id} [put]
func (h *handler) UpdateUser(ctx *gin.Context) {
	var req userRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	u, err := h.svc.UpdateUser(ctx.Param("id"), req.Name, req.Role)
	if err != nil {
		writeRBACError(ctx, err)
		return
	}
	if req.Password != "" {
		if err := h.svc.SetPassword(u.ID, req.Password); err != nil {
			writeRBACError(ctx, err)
			return
		}
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": u})
}

// Login exchanges e-mail + password for a 24h RBAC session token. Public route
// (no apikey); rate limiting applies at the engine level.
// @Summary RBAC password login
// @Description Verify e-mail + password (bcrypt) and issue a 24h RBAC token for the user's role.
// @Tags RBAC
// @Accept json
// @Produce json
// @Param message body loginRequest true "Credentials"
// @Success 200 {object} docmodels.Envelope{data=loginResponse} "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid input"
// @Failure 401 {object} docmodels.ErrorResponse "Invalid credentials"
// @Router /rbac/login [post]
func (h *handler) Login(ctx *gin.Context) {
	var req loginRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	raw, view, err := h.svc.Login(req.Email, req.Password)
	if err != nil {
		if errors.Is(err, rbac.ErrUnauthorized) {
			ctx.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
			return
		}
		writeRBACError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": loginResponse{Token: raw, TokenInfo: *view}})
}

// DeleteUser deletes an RBAC user (revoking their tokens).
// @Summary Delete RBAC user
// @Tags RBAC
// @Produce json
// @Param id path string true "User ID"
// @Success 200 {object} docmodels.Envelope "success"
// @Failure 404 {object} docmodels.ErrorResponse "Not found"
// @Router /rbac/users/{id} [delete]
func (h *handler) DeleteUser(ctx *gin.Context) {
	if err := h.svc.DeleteUser(ctx.Param("id")); err != nil {
		writeRBACError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "success"})
}

// ListTokens lists RBAC tokens (no token secrets).
// @Summary List RBAC tokens
// @Tags RBAC
// @Produce json
// @Success 200 {object} docmodels.Envelope{data=[]rbac.TokenView} "success"
// @Router /rbac/tokens [get]
func (h *handler) ListTokens(ctx *gin.Context) {
	tokens, err := h.svc.ListTokens()
	if err != nil {
		writeRBACError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": tokens})
}

// CreateToken creates a scoped RBAC token and returns the plaintext once.
// @Summary Create RBAC token
// @Tags RBAC
// @Accept json
// @Produce json
// @Param message body tokenRequest true "Token"
// @Success 200 {object} docmodels.Envelope{data=tokenCreatedResponse} "success"
// @Failure 400 {object} docmodels.ErrorResponse "Invalid input"
// @Failure 404 {object} docmodels.ErrorResponse "User not found"
// @Router /rbac/tokens [post]
func (h *handler) CreateToken(ctx *gin.Context) {
	var req tokenRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	raw, view, err := h.svc.CreateToken(req.UserID, req.Name, req.InstanceIDs, req.ExpiresAt)
	if err != nil {
		writeRBACError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": tokenCreatedResponse{Token: raw, TokenInfo: *view}})
}

// RevokeToken revokes an RBAC token.
// @Summary Revoke RBAC token
// @Tags RBAC
// @Produce json
// @Param id path string true "Token ID"
// @Success 200 {object} docmodels.Envelope "success"
// @Failure 404 {object} docmodels.ErrorResponse "Not found"
// @Router /rbac/tokens/{id} [delete]
func (h *handler) RevokeToken(ctx *gin.Context) {
	if err := h.svc.RevokeToken(ctx.Param("id")); err != nil {
		writeRBACError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "success"})
}
