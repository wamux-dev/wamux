package user_handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	user_service "github.com/wamux-dev/wamux/pkg/user/service"
)

type avatarsStubService struct {
	user_service.UserService
	results []user_service.AvatarResult
	err     error
	gotData *user_service.GetAvatarsStruct
	calls   int
}

func (s *avatarsStubService) GetAvatars(_ context.Context, data *user_service.GetAvatarsStruct, _ *instance_model.Instance) ([]user_service.AvatarResult, error) {
	s.calls++
	s.gotData = data
	return s.results, s.err
}

func newAvatarsRouter(svc user_service.UserService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("instance", &instance_model.Instance{Id: "inst-1"})
	})
	r.POST("/user/avatars", NewUserHandler(svc).GetAvatars)
	return r
}

type avatarsEnvelope struct {
	Message string                      `json:"message"`
	Data    []user_service.AvatarResult `json:"data"`
}

func TestGetAvatarsOKPreservesOrderAndPreview(t *testing.T) {
	svc := &avatarsStubService{results: []user_service.AvatarResult{
		{JID: "5511999999999@s.whatsapp.net", URL: "https://pps.example/1.jpg", ID: "1", Type: "preview"},
		{JID: "5511888888888@s.whatsapp.net", Error: "rate_limited"},
		{JID: "120363000000000001@g.us"},
	}}
	r := newAvatarsRouter(svc)

	body := `{"number":["5511999999999@s.whatsapp.net","5511888888888@s.whatsapp.net","120363000000000001@g.us"],"preview":true}`
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/user/avatars", strings.NewReader(body)))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", w.Code, w.Body.String())
	}
	var env avatarsEnvelope
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(env.Data) != 3 {
		t.Fatalf("data len = %d, want 3 (%s)", len(env.Data), w.Body.String())
	}
	if env.Data[0].URL == "" || env.Data[0].Error != "" {
		t.Fatalf("first result = %+v, want url without error", env.Data[0])
	}
	if env.Data[1].Error != "rate_limited" || env.Data[1].URL != "" {
		t.Fatalf("second result = %+v, want rate_limited error", env.Data[1])
	}
	if env.Data[2].JID != "120363000000000001@g.us" || env.Data[2].URL != "" || env.Data[2].Error != "" {
		t.Fatalf("third result = %+v, want definitive no-picture", env.Data[2])
	}
	if svc.gotData == nil || !svc.gotData.Preview || len(svc.gotData.Number) != 3 {
		t.Fatalf("service data = %+v, want preview with 3 numbers", svc.gotData)
	}
}

func TestGetAvatarsSingleStringBindsAsOne(t *testing.T) {
	svc := &avatarsStubService{results: []user_service.AvatarResult{{JID: "5511999999999"}}}
	r := newAvatarsRouter(svc)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/user/avatars", strings.NewReader(`{"number":"5511999999999"}`)))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", w.Code, w.Body.String())
	}
	if svc.gotData == nil || len(svc.gotData.Number) != 1 || svc.gotData.Number[0] != "5511999999999" {
		t.Fatalf("service numbers = %+v, want single bound number", svc.gotData)
	}
}

func TestGetAvatarsEmptyAndTooManyRejected(t *testing.T) {
	svc := &avatarsStubService{}
	r := newAvatarsRouter(svc)

	for name, body := range map[string]string{
		"empty array":  `{"number":[]}`,
		"missing":      `{"preview":true}`,
		"empty string": `{"number":""}`,
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/user/avatars", strings.NewReader(body)))
		if w.Code != http.StatusBadRequest {
			t.Fatalf("%s: status = %d, want 400 (body %s)", name, w.Code, w.Body.String())
		}
	}
	if svc.calls != 0 {
		t.Fatalf("service calls = %d, want 0 for invalid input", svc.calls)
	}

	var sb strings.Builder
	sb.WriteString(`{"number":[`)
	for i := 0; i <= user_service.MaxAvatarBatch; i++ {
		if i > 0 {
			sb.WriteString(",")
		}
		fmt.Fprintf(&sb, `"5511999%04d"`, i)
	}
	sb.WriteString(`]}`)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/user/avatars", strings.NewReader(sb.String())))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("too many: status = %d, want 400 (body %s)", w.Code, w.Body.String())
	}
	if svc.calls != 0 {
		t.Fatalf("service calls = %d, want 0 for oversized batch", svc.calls)
	}
}

func TestGetAvatarsAllRateLimitedMapsTo429Code(t *testing.T) {
	svc := &avatarsStubService{err: user_service.ErrAvatarRateLimited}
	r := newAvatarsRouter(svc)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/user/avatars", strings.NewReader(`{"number":["5511999999999"]}`)))

	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429 (body %s)", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "AVATAR_RATE_LIMITED") {
		t.Fatalf("body = %s, want AVATAR_RATE_LIMITED code", w.Body.String())
	}
}
