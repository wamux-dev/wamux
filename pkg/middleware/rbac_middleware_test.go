package auth_middleware

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/wamux-dev/wamux/pkg/config"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	instance_service "github.com/wamux-dev/wamux/pkg/instance/service"
	"github.com/wamux-dev/wamux/pkg/rbac"
)

type rbacFakeInstances struct {
	instance_service.InstanceService
	instances map[string]*instance_model.Instance
}

func (f *rbacFakeInstances) GetInstanceByToken(string) (*instance_model.Instance, error) {
	return nil, errors.New("not an instance token")
}

func (f *rbacFakeInstances) Info(id string) (*instance_model.Instance, error) {
	if inst, ok := f.instances[id]; ok {
		return inst, nil
	}
	return nil, errors.New("not found")
}

type fakeScopedResolver struct {
	p   *rbac.Principal
	err error
}

func (f fakeScopedResolver) ResolveToken(string) (*rbac.Principal, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.p, nil
}

func rbacRouter(principal *rbac.Principal, method, path, token, instanceHeader string) (*httptest.ResponseRecorder, *instance_model.Instance) {
	gin.SetMode(gin.TestMode)
	svc := &rbacFakeInstances{instances: map[string]*instance_model.Instance{
		"inst-1": {Id: "inst-1"},
		"inst-2": {Id: "inst-2"},
	}}
	m := NewMiddleware(&config.Config{GlobalApiKey: "admin"}, svc)
	m.SetScopedTokens(fakeScopedResolver{p: principal})

	r := gin.New()
	var seen *instance_model.Instance
	handler := func(c *gin.Context) {
		seen, _ = c.MustGet("instance").(*instance_model.Instance)
		c.Status(http.StatusOK)
	}
	switch method {
	case http.MethodGet:
		r.GET(path, m.Auth, handler)
	case http.MethodPost:
		r.POST(path, m.Auth, handler)
	}
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, nil)
	req.Header.Set("apikey", token)
	if instanceHeader != "" {
		req.Header.Set("X-Instance-Id", instanceHeader)
	}
	r.ServeHTTP(w, req)
	return w, seen
}

func TestScopedTokenResolvesInstanceAndScope(t *testing.T) {
	op := &rbac.Principal{Role: rbac.RoleOperator, InstanceIDs: []string{"inst-1"}}
	// Single-instance scope needs no header.
	w, inst := rbacRouter(op, http.MethodPost, "/x", rbac.TokenPrefix+"abc", "")
	if w.Code != http.StatusOK || inst == nil || inst.Id != "inst-1" {
		t.Fatalf("single scope: code=%d inst=%+v", w.Code, inst)
	}
	// Out-of-scope instance is forbidden.
	w, _ = rbacRouter(op, http.MethodPost, "/x", rbac.TokenPrefix+"abc", "inst-2")
	if w.Code != http.StatusForbidden {
		t.Fatalf("out of scope: code=%d, want 403", w.Code)
	}
	// Explicit in-scope header works.
	w, inst = rbacRouter(op, http.MethodPost, "/x", rbac.TokenPrefix+"abc", "inst-1")
	if w.Code != http.StatusOK || inst == nil || inst.Id != "inst-1" {
		t.Fatalf("header scope: code=%d inst=%+v", w.Code, inst)
	}
}

func TestViewerTokenIsReadOnly(t *testing.T) {
	viewer := &rbac.Principal{Role: rbac.RoleViewer, InstanceIDs: []string{"inst-1"}, ReadOnly: true}
	w, _ := rbacRouter(viewer, http.MethodGet, "/x", rbac.TokenPrefix+"abc", "")
	if w.Code != http.StatusOK {
		t.Fatalf("viewer GET: code=%d", w.Code)
	}
	w, _ = rbacRouter(viewer, http.MethodPost, "/x", rbac.TokenPrefix+"abc", "")
	if w.Code != http.StatusForbidden {
		t.Fatalf("viewer POST: code=%d, want 403", w.Code)
	}
}

func TestAuthAdminAcceptsAdminRBACTokenOnly(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name string
		p    *rbac.Principal
		want int
	}{
		{"admin", &rbac.Principal{Role: rbac.RoleAdmin}, http.StatusOK},
		{"operator", &rbac.Principal{Role: rbac.RoleOperator}, http.StatusForbidden},
		{"viewer", &rbac.Principal{Role: rbac.RoleViewer, ReadOnly: true}, http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := NewMiddleware(&config.Config{GlobalApiKey: "admin"}, &rbacFakeInstances{})
			m.SetScopedTokens(fakeScopedResolver{p: tc.p})
			r := gin.New()
			r.GET("/admin", m.AuthAdmin, func(c *gin.Context) { c.Status(http.StatusOK) })
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/admin", nil)
			req.Header.Set("apikey", rbac.TokenPrefix+"abc")
			r.ServeHTTP(w, req)
			if w.Code != tc.want {
				t.Fatalf("code = %d, want %d", w.Code, tc.want)
			}
		})
	}
}
