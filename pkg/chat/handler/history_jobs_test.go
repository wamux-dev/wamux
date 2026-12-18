package chat_handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	chat_service "github.com/wamux-dev/wamux/pkg/chat/service"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
)

type stubHistoryJobChatService struct {
	chat_service.ChatService
	job    *chat_service.HistorySyncJob
	jobs   []chat_service.HistorySyncJob
	err    error
	lastID string
}

func (s *stubHistoryJobChatService) CreateHistorySyncJob(data *chat_service.HistorySyncRequestStruct, _ *instance_model.Instance) (*chat_service.HistorySyncJob, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.job, nil
}
func (s *stubHistoryJobChatService) ListHistorySyncJobs(*instance_model.Instance) []chat_service.HistorySyncJob {
	return s.jobs
}
func (s *stubHistoryJobChatService) GetHistorySyncJob(id string, _ *instance_model.Instance) (*chat_service.HistorySyncJob, error) {
	s.lastID = id
	if s.err != nil {
		return nil, s.err
	}
	return s.job, nil
}
func (s *stubHistoryJobChatService) CancelHistorySyncJob(id string, _ *instance_model.Instance) (*chat_service.HistorySyncJob, error) {
	s.lastID = id
	if s.err != nil {
		return nil, s.err
	}
	cancelled := *s.job
	cancelled.Status = chat_service.HistorySyncJobCancelled
	return &cancelled, nil
}
func (s *stubHistoryJobChatService) ResumeHistorySyncJob(id string, _ *instance_model.Instance) (*chat_service.HistorySyncJob, error) {
	s.lastID = id
	if s.err != nil {
		return nil, s.err
	}
	resumed := *s.job
	resumed.Status = chat_service.HistorySyncJobQueued
	return &resumed, nil
}
func (s *stubHistoryJobChatService) SetHistorySyncObserver(chat_service.HistorySyncObserver) {}

func newHistoryJobRouter(svc *stubHistoryJobChatService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("instance", &instance_model.Instance{Id: "inst-1"})
	})
	h := &chatHandler{chatService: svc}
	r.POST("/chat/history-sync/jobs", h.CreateHistorySyncJob)
	r.GET("/chat/history-sync/jobs", h.ListHistorySyncJobs)
	r.GET("/chat/history-sync/jobs/:jobId", h.GetHistorySyncJob)
	r.DELETE("/chat/history-sync/jobs/:jobId", h.CancelHistorySyncJob)
	r.POST("/chat/history-sync/jobs/:jobId/resume", h.ResumeHistorySyncJob)
	return r
}

func TestHistorySyncJobRoutes(t *testing.T) {
	svc := &stubHistoryJobChatService{
		job:  &chat_service.HistorySyncJob{ID: "job-1", InstanceID: "inst-1", Chat: "c1", Status: chat_service.HistorySyncJobQueued, Count: 50},
		jobs: []chat_service.HistorySyncJob{{ID: "job-1", Status: chat_service.HistorySyncJobQueued}},
	}
	r := newHistoryJobRouter(svc)

	req := httptest.NewRequest(http.MethodPost, "/chat/history-sync/jobs", strings.NewReader(`{"chat":"c1","count":50}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusAccepted || !strings.Contains(w.Body.String(), `"job_id":"job-1"`) {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}

	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/chat/history-sync/jobs", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"job-1"`) {
		t.Fatalf("list: %d %s", w.Code, w.Body.String())
	}

	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/chat/history-sync/jobs/job-1", nil))
	if w.Code != http.StatusOK || svc.lastID != "job-1" {
		t.Fatalf("get: %d %s id=%q", w.Code, w.Body.String(), svc.lastID)
	}

	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/chat/history-sync/jobs/job-1", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"status":"cancelled"`) {
		t.Fatalf("cancel: %d %s", w.Code, w.Body.String())
	}

	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/chat/history-sync/jobs/job-1/resume", nil))
	if w.Code != http.StatusAccepted || !strings.Contains(w.Body.String(), `"status":"queued"`) {
		t.Fatalf("resume: %d %s", w.Code, w.Body.String())
	}

	svc.err = chat_service.ErrHistorySyncJobNotFound
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/chat/history-sync/jobs/missing", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("missing: %d %s", w.Code, w.Body.String())
	}
	svc.err = nil
	req = httptest.NewRequest(http.MethodPost, "/chat/history-sync/jobs", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("empty create: %d %s", w.Code, w.Body.String())
	}
	svc.err = errors.New("boom")
	req = httptest.NewRequest(http.MethodPost, "/chat/history-sync/jobs", strings.NewReader(`{"chat":"c1"}`))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var body map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if w.Code != http.StatusInternalServerError || body["error"] != "boom" {
		t.Fatalf("error create: %d %s", w.Code, w.Body.String())
	}
}
