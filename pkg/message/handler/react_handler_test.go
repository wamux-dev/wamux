package message_handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	instance_model "github.com/felipeestevanatto/wamux/pkg/instance/model"
	message_service "github.com/felipeestevanatto/wamux/pkg/message/service"
)

type reactStubService struct {
	message_service.MessageService
	got *message_service.ReactStruct
}

func (s *reactStubService) React(data *message_service.ReactStruct, _ *instance_model.Instance) (*message_service.MessageSendStruct, error) {
	s.got = data
	return &message_service.MessageSendStruct{}, nil
}

func TestReactAcceptsEmptyReactionAsRemoval(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, body := range []string{
		`{"number":"5511999999999","id":"3EB0TEST","reaction":""}`,
		`{"number":"5511999999999","id":"3EB0TEST","reaction":"remove"}`,
		`{"number":"5511999999999","id":"3EB0TEST"}`,
	} {
		svc := &reactStubService{}
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set("instance", &instance_model.Instance{Id: "inst-1"})
		})
		h := NewMessageHandler(svc, "test-secret")
		r.POST("/message/react", h.React)

		req := httptest.NewRequest(http.MethodPost, "/message/react", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("body %s: status = %d, want 200 (response %s)", body, w.Code, w.Body.String())
		}
		if svc.got == nil {
			t.Fatalf("body %s: service was not called", body)
		}
	}
}
