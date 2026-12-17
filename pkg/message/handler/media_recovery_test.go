package message_handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	message_service "github.com/wamux-dev/wamux/pkg/message/service"
)

type stubMediaRecoveryService struct {
	message_service.MessageService
	messageID string
	result    *message_service.MediaRecoveryResult
	err       error
}

func (s *stubMediaRecoveryService) RecoverMedia(messageID string, _ *instance_model.Instance) (*message_service.MediaRecoveryResult, error) {
	s.messageID = messageID
	if s.err != nil {
		return nil, s.err
	}
	return s.result, nil
}

func newMediaRecoveryRouter(svc message_service.MessageService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("instance", &instance_model.Instance{Id: "inst-1"})
	})
	h := NewMessageHandler(svc, "test-secret")
	r.POST("/chat/media/:messageId/retry", h.RecoverMedia)
	return r
}

func postMediaRetry(t *testing.T, r *gin.Engine, id string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/chat/media/"+id+"/retry", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestRecoverMediaReturnsRecoveredStatus(t *testing.T) {
	svc := &stubMediaRecoveryService{result: &message_service.MediaRecoveryResult{Status: message_service.MediaRecoveryRecovered}}
	w := postMediaRetry(t, newMediaRecoveryRouter(svc), "MSG1")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", w.Code, w.Body.String())
	}
	if svc.messageID != "MSG1" {
		t.Fatalf("messageID = %q", svc.messageID)
	}
	var body struct {
		Message string `json:"message"`
		Data    struct {
			Status string `json:"status"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Data.Status != message_service.MediaRecoveryRecovered {
		t.Fatalf("status = %q, body %s", body.Data.Status, w.Body.String())
	}
}

func TestRecoverMediaReturnsPendingStatus(t *testing.T) {
	svc := &stubMediaRecoveryService{result: &message_service.MediaRecoveryResult{Status: message_service.MediaRecoveryPending}}
	w := postMediaRetry(t, newMediaRecoveryRouter(svc), "MSG1")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", w.Code, w.Body.String())
	}
	if !json.Valid(w.Body.Bytes()) || !strings.Contains(w.Body.String(), `"status":"pending"`) {
		t.Fatalf("body = %s", w.Body.String())
	}
}

func TestRecoverMediaMapsServiceErrors(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"not found", message_service.ErrMediaNotFound, http.StatusNotFound},
		{"not recoverable", message_service.ErrMediaNotRecoverable, http.StatusBadRequest},
		{"too large", message_service.ErrMediaTooLarge, http.StatusRequestEntityTooLarge},
		{"storage off", message_service.ErrMediaStorageNotConfigured, http.StatusServiceUnavailable},
		{"other", errors.New("boom"), http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := postMediaRetry(t, newMediaRecoveryRouter(&stubMediaRecoveryService{err: tc.err}), "MSG1")
			if w.Code != tc.want {
				t.Fatalf("status = %d, want %d, body %s", w.Code, tc.want, w.Body.String())
			}
			if tc.err == message_service.ErrMediaNotRecoverable && !strings.Contains(w.Body.String(), `"code":"media_reference_unavailable"`) {
				t.Fatalf("unrecoverable response lacks code: %s", w.Body.String())
			}
		})
	}
}

func TestRecoverMediaRequiresMessageID(t *testing.T) {
	svc := &stubMediaRecoveryService{result: &message_service.MediaRecoveryResult{Status: message_service.MediaRecoveryRecovered}}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/chat/media//retry", nil)
	c.Params = gin.Params{{Key: "messageId", Value: ""}}
	c.Set("instance", &instance_model.Instance{Id: "inst-1"})
	(&messageHandler{messageService: svc}).RecoverMedia(c)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body %s", w.Code, w.Body.String())
	}
}
