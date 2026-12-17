package proxy_pool_handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	proxy_pool_service "github.com/wamux-dev/wamux/pkg/proxypool/service"
)

type fakeService struct {
	listErr    error
	createErr  error
	updateErr  error
	deleteErr  error
	releaseErr error
	entries    []proxy_pool_service.EntryView
	createdID  string
	updatedID  string
	deletedID  string
	releasedID string
	lastCreate *proxy_pool_service.CreateInput
	lastUpdate *proxy_pool_service.UpdateInput
}

func (f *fakeService) List(context.Context) ([]proxy_pool_service.EntryView, error) {
	return f.entries, f.listErr
}
func (f *fakeService) Create(_ context.Context, in *proxy_pool_service.CreateInput) (*proxy_pool_service.EntryView, error) {
	f.lastCreate = in
	if f.createErr != nil {
		return nil, f.createErr
	}
	return &proxy_pool_service.EntryView{ID: "new-id", Label: in.Label, ProxyURL: "socks5://u:xxxxx@host:1080", MaxDevices: 1, Enabled: true}, nil
}
func (f *fakeService) Update(_ context.Context, id string, in *proxy_pool_service.UpdateInput) (*proxy_pool_service.EntryView, error) {
	f.updatedID = id
	f.lastUpdate = in
	if f.updateErr != nil {
		return nil, f.updateErr
	}
	return &proxy_pool_service.EntryView{ID: id}, nil
}
func (f *fakeService) Delete(_ context.Context, id string) error {
	f.deletedID = id
	return f.deleteErr
}
func (f *fakeService) Release(_ context.Context, instanceID string) error {
	f.releasedID = instanceID
	return f.releaseErr
}

func routerFor(svc *fakeService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	h := NewHandler(svc)
	r := gin.New()
	r.GET("/instance/proxy-pool", h.List)
	r.POST("/instance/proxy-pool", h.Create)
	r.PUT("/instance/proxy-pool/:id", h.Update)
	r.DELETE("/instance/proxy-pool/:id", h.Delete)
	r.POST("/instance/proxy-pool/release/:instanceId", h.Release)
	return r
}

func doReq(r *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestListReturnsMaskedEntriesEnvelope(t *testing.T) {
	svc := &fakeService{entries: []proxy_pool_service.EntryView{{
		ID: "p1", Label: "lp", ProxyURL: "socks5://u:xxxxx@host:1080", MaxDevices: 2, Enabled: true, AssignedCount: 1, HasPassword: true,
	}}}
	w := doReq(routerFor(svc), http.MethodGet, "/instance/proxy-pool", "")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", w.Code, w.Body)
	}
	var body struct {
		Message string                         `json:"message"`
		Data    []proxy_pool_service.EntryView `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Message != "success" || len(body.Data) != 1 || body.Data[0].AssignedCount != 1 || body.Data[0].ProxyURL != "socks5://u:xxxxx@host:1080" {
		t.Fatalf("body = %+v", body)
	}
}

func TestCreateUpdateDeleteStatusMapping(t *testing.T) {
	svc := &fakeService{}
	r := routerFor(svc)

	if w := doReq(r, http.MethodPost, "/instance/proxy-pool", `{"label":"x","proxy_url":"socks5://u:p@host:1080"}`); w.Code != http.StatusOK {
		t.Fatalf("create status = %d body=%s", w.Code, w.Body)
	}
	if svc.lastCreate == nil || svc.lastCreate.ProxyURL != "socks5://u:p@host:1080" {
		t.Fatalf("create input = %+v", svc.lastCreate)
	}
	svc.createErr = proxy_pool_service.ErrInvalidProxy
	if w := doReq(r, http.MethodPost, "/instance/proxy-pool", `{"host":"h"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("invalid create status = %d", w.Code)
	}
	if w := doReq(r, http.MethodPost, "/instance/proxy-pool", `{bad`); w.Code != http.StatusBadRequest {
		t.Fatalf("bad json status = %d", w.Code)
	}

	if w := doReq(r, http.MethodPut, "/instance/proxy-pool/p1", `{"max_devices":3}`); w.Code != http.StatusOK || svc.updatedID != "p1" {
		t.Fatalf("update status = %d id=%q", w.Code, svc.updatedID)
	}
	for _, tc := range []struct {
		err  error
		want int
	}{
		{proxy_pool_service.ErrEntryNotFound, http.StatusNotFound},
		{proxy_pool_service.ErrCapacityBelowAssigned, http.StatusConflict},
		{proxy_pool_service.ErrInvalidProxy, http.StatusBadRequest},
	} {
		svc.updateErr = tc.err
		if w := doReq(r, http.MethodPut, "/instance/proxy-pool/p1", `{"max_devices":3}`); w.Code != tc.want {
			t.Errorf("update err %v status = %d, want %d", tc.err, w.Code, tc.want)
		}
	}

	if w := doReq(r, http.MethodDelete, "/instance/proxy-pool/p1", ""); w.Code != http.StatusOK || svc.deletedID != "p1" {
		t.Fatalf("delete status = %d id=%q", w.Code, svc.deletedID)
	}
	svc.deleteErr = proxy_pool_service.ErrEntryInUse
	if w := doReq(r, http.MethodDelete, "/instance/proxy-pool/p1", ""); w.Code != http.StatusConflict {
		t.Fatalf("delete in use status = %d", w.Code)
	}
	svc.deleteErr = proxy_pool_service.ErrEntryNotFound
	if w := doReq(r, http.MethodDelete, "/instance/proxy-pool/missing", ""); w.Code != http.StatusNotFound {
		t.Fatalf("delete missing status = %d", w.Code)
	}
}

func TestReleaseStatusMapping(t *testing.T) {
	svc := &fakeService{}
	r := routerFor(svc)
	if w := doReq(r, http.MethodPost, "/instance/proxy-pool/release/inst-1", ""); w.Code != http.StatusOK || svc.releasedID != "inst-1" {
		t.Fatalf("release status = %d id=%q", w.Code, svc.releasedID)
	}
	svc.releaseErr = proxy_pool_service.ErrAssignmentNotFound
	w := doReq(r, http.MethodPost, "/instance/proxy-pool/release/inst-1", "")
	if w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), "PROXY_POOL_ASSIGNMENT_NOT_FOUND") {
		t.Fatalf("release missing status=%d body=%s", w.Code, w.Body)
	}
	svc.releaseErr = errors.New("db down")
	if w := doReq(r, http.MethodPost, "/instance/proxy-pool/release/inst-1", ""); w.Code != http.StatusInternalServerError {
		t.Fatalf("release failure status = %d", w.Code)
	}
}
