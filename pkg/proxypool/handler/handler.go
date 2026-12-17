package proxy_pool_handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/wamux-dev/wamux/pkg/audit"
	docmodels "github.com/wamux-dev/wamux/pkg/docmodels"
	proxy_pool_service "github.com/wamux-dev/wamux/pkg/proxypool/service"
)

// Keep docmodels referenced so swag's source parser keeps the alias in scope.
var _ = docmodels.Envelope{}

type Handler interface {
	List(ctx *gin.Context)
	Create(ctx *gin.Context)
	Update(ctx *gin.Context)
	Delete(ctx *gin.Context)
	Release(ctx *gin.Context)
}

type handler struct {
	service proxy_pool_service.HandlerService
}

func NewHandler(service proxy_pool_service.HandlerService) Handler {
	return &handler{service: service}
}

func (h *handler) fail(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, proxy_pool_service.ErrInvalidProxy):
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, proxy_pool_service.ErrEntryNotFound):
		ctx.JSON(http.StatusNotFound, gin.H{"error": err.Error(), "code": "PROXY_POOL_ENTRY_NOT_FOUND"})
	case errors.Is(err, proxy_pool_service.ErrAssignmentNotFound):
		ctx.JSON(http.StatusNotFound, gin.H{"error": err.Error(), "code": "PROXY_POOL_ASSIGNMENT_NOT_FOUND"})
	case errors.Is(err, proxy_pool_service.ErrEntryInUse):
		ctx.JSON(http.StatusConflict, gin.H{"error": err.Error(), "code": "PROXY_POOL_ENTRY_IN_USE"})
	case errors.Is(err, proxy_pool_service.ErrCapacityBelowAssigned):
		ctx.JSON(http.StatusConflict, gin.H{"error": err.Error(), "code": "PROXY_POOL_CAPACITY_BELOW_ASSIGNED"})
	case errors.Is(err, proxy_pool_service.ErrPoolExhausted):
		ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error(), "code": "PROXY_POOL_EXHAUSTED"})
	default:
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}

// ListProxyPool lists the admin proxy pool with masked credentials.
// @Summary List the proxy pool
// @Description Lists registered pool proxies with max_devices, enabled and assigned_count. Passwords are masked as xxxxx.
// @Tags Proxy Pool
// @Produce json
// @Success 200 {object} docmodels.Envelope{data=[]proxy_pool_service.EntryView} "proxy pool entries"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /instance/proxy-pool [get]
func (h *handler) List(ctx *gin.Context) {
	entries, err := h.service.List(ctx.Request.Context())
	if err != nil {
		h.fail(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": entries})
}

// CreateProxyPoolEntry adds a proxy to the pool.
// @Summary Add a proxy to the pool
// @Description Adds an enabled proxy entry. proxy_url must be http://, https:// or socks5:// with host and port; max_devices defaults to 1. The password is encrypted at rest and never returned.
// @Tags Proxy Pool
// @Accept json
// @Produce json
// @Param body body proxy_pool_service.CreateInput true "Proxy pool entry"
// @Success 200 {object} docmodels.Envelope{data=proxy_pool_service.EntryView} "created entry"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /instance/proxy-pool [post]
func (h *handler) Create(ctx *gin.Context) {
	var in proxy_pool_service.CreateInput
	if err := ctx.ShouldBindJSON(&in); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	view, err := h.service.Create(ctx.Request.Context(), &in)
	if err != nil {
		h.fail(ctx, err)
		return
	}
	audit.Record("admin", "proxy_pool.create", view.ID, map[string]any{
		"label": view.Label, "max_devices": view.MaxDevices, "enabled": view.Enabled,
	})
	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": view})
}

// UpdateProxyPoolEntry edits a pool proxy.
// @Summary Edit a proxy in the pool
// @Description Updates the entry; omitted fields are preserved. Disabling stops new assignments but keeps existing ones. max_devices cannot be lowered below assigned_count. Changing the proxy address updates every assigned instance.
// @Tags Proxy Pool
// @Accept json
// @Produce json
// @Param id path string true "Proxy pool entry id"
// @Param body body proxy_pool_service.UpdateInput true "Fields to update"
// @Success 200 {object} docmodels.Envelope{data=proxy_pool_service.EntryView} "updated entry"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 404 {object} docmodels.ErrorResponse "Entry not found"
// @Failure 409 {object} docmodels.ErrorResponse "Capacity below assigned count"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /instance/proxy-pool/{id} [put]
func (h *handler) Update(ctx *gin.Context) {
	id := ctx.Param("id")
	if id == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "id is required"})
		return
	}
	var in proxy_pool_service.UpdateInput
	if err := ctx.ShouldBindJSON(&in); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	view, err := h.service.Update(ctx.Request.Context(), id, &in)
	if err != nil {
		h.fail(ctx, err)
		return
	}
	audit.Record("admin", "proxy_pool.update", id, map[string]any{
		"label": view.Label, "max_devices": view.MaxDevices, "enabled": view.Enabled,
	})
	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": view})
}

// DeleteProxyPoolEntry removes a pool proxy.
// @Summary Delete a proxy from the pool
// @Description Removes an entry. Returns 409 while instances are still assigned to it; release them first.
// @Tags Proxy Pool
// @Param id path string true "Proxy pool entry id"
// @Success 200 {object} docmodels.Envelope "deleted"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 404 {object} docmodels.ErrorResponse "Entry not found"
// @Failure 409 {object} docmodels.ErrorResponse "Entry still has assignments"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /instance/proxy-pool/{id} [delete]
func (h *handler) Delete(ctx *gin.Context) {
	id := ctx.Param("id")
	if id == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "id is required"})
		return
	}
	if err := h.service.Delete(ctx.Request.Context(), id); err != nil {
		h.fail(ctx, err)
		return
	}
	audit.Record("admin", "proxy_pool.delete", id, nil)
	ctx.JSON(http.StatusOK, gin.H{"message": "success"})
}

// ReleaseProxyPoolAssignment frees an instance's pool slot.
// @Summary Release an instance's pool proxy
// @Description Frees the pool slot held by an instance and clears its saved proxy. The next connect assigns a pool proxy again.
// @Tags Proxy Pool
// @Produce json
// @Param instanceId path string true "Instance id"
// @Success 200 {object} docmodels.Envelope "released"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 404 {object} docmodels.ErrorResponse "No pool assignment for this instance"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /instance/proxy-pool/release/{instanceId} [post]
func (h *handler) Release(ctx *gin.Context) {
	instanceID := ctx.Param("instanceId")
	if instanceID == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "instanceId is required"})
		return
	}
	if err := h.service.Release(ctx.Request.Context(), instanceID); err != nil {
		h.fail(ctx, err)
		return
	}
	audit.Record("admin", "proxy_pool.release", instanceID, nil)
	ctx.JSON(http.StatusOK, gin.H{"message": "success"})
}
