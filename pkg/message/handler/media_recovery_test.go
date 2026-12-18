package message_handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	message_model "github.com/wamux-dev/wamux/pkg/message/model"
	message_service "github.com/wamux-dev/wamux/pkg/message/service"
)

type stubMediaRecoveryService struct {
	message_service.MessageService
	messageID      string
	result         *message_service.MediaRecoveryResult
	batchChat      string
	batchLimit     int
	batch          *message_service.MediaBatchRecoveryResult
	batchErr       error
	err            error
	audit          *message_service.MediaAuditState
	auditOptions   *message_service.MediaAuditRequestStruct
	jobs           []message_service.MediaRecoveryJob
	archiveChat    string
	archivePayload string
	contextQuery   *message_service.HistoryContextQuery
	contextResult  *message_service.HistoryContextResult
	contextErr     error
	galleryQuery   *message_service.MediaGalleryQuery
	galleryPage    *message_service.HistoryPage
	contactJid     string
	contactInfo    *message_service.ContactInfoResult
}

func (s *stubMediaRecoveryService) RecoverMedia(messageID string, _ *instance_model.Instance) (*message_service.MediaRecoveryResult, error) {
	s.messageID = messageID
	if s.err != nil {
		return nil, s.err
	}
	return s.result, nil
}

func (s *stubMediaRecoveryService) RecoverChatMedia(data *message_service.RecoverChatMediaStruct, _ *instance_model.Instance) (*message_service.MediaBatchRecoveryResult, error) {
	s.batchChat = data.Chat
	s.batchLimit = data.Limit
	if s.batchErr != nil {
		return nil, s.batchErr
	}
	return s.batch, nil
}

func (s *stubMediaRecoveryService) ListMediaRecoveryJobs(_ *instance_model.Instance) []message_service.MediaRecoveryJob {
	return s.jobs
}

func (s *stubMediaRecoveryService) StartMediaAudit(data *message_service.MediaAuditRequestStruct, _ *instance_model.Instance) (*message_service.MediaAuditState, error) {
	s.auditOptions = data
	if s.err != nil {
		return nil, s.err
	}
	if s.audit == nil {
		s.audit = &message_service.MediaAuditState{Status: message_service.MediaAuditRunning}
	}
	return s.audit, nil
}

func (s *stubMediaRecoveryService) GetMediaAudit(_ *instance_model.Instance) (*message_service.MediaAuditState, error) {
	if s.err != nil {
		return nil, s.err
	}
	if s.audit == nil {
		s.audit = &message_service.MediaAuditState{Status: message_service.MediaAuditIdle}
	}
	return s.audit, nil
}

func (s *stubMediaRecoveryService) CancelMediaAudit(_ *instance_model.Instance) (*message_service.MediaAuditState, error) {
	if s.audit == nil {
		s.audit = &message_service.MediaAuditState{Status: message_service.MediaAuditIdle}
	}
	s.audit.Status = message_service.MediaAuditCancelled
	return s.audit, nil
}

func (s *stubMediaRecoveryService) ArchiveChatMedia(chat string, _ *instance_model.Instance, w io.Writer) (int, error) {
	s.archiveChat = chat
	if s.err != nil {
		return 0, s.err
	}
	_, err := io.WriteString(w, s.archivePayload)
	return 1, err
}

func (s *stubMediaRecoveryService) GetHistoryContext(data *message_service.HistoryContextQuery, _ *instance_model.Instance) (*message_service.HistoryContextResult, error) {
	s.contextQuery = data
	if s.contextErr != nil {
		return nil, s.contextErr
	}
	return s.contextResult, nil
}

func (s *stubMediaRecoveryService) GetMediaGallery(data *message_service.MediaGalleryQuery, _ *instance_model.Instance) (*message_service.HistoryPage, error) {
	s.galleryQuery = data
	if s.err != nil {
		return nil, s.err
	}
	return s.galleryPage, nil
}

func (s *stubMediaRecoveryService) ContactInfo(_ *instance_model.Instance, jid string) (*message_service.ContactInfoResult, error) {
	s.contactJid = jid
	if s.err != nil {
		return nil, s.err
	}
	return s.contactInfo, nil
}

func newMediaRecoveryRouter(svc message_service.MessageService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("instance", &instance_model.Instance{Id: "inst-1"})
	})
	h := NewMessageHandler(svc, "test-secret")
	r.POST("/chat/media/recover", h.RecoverChatMedia)
	r.POST("/chat/media/:messageId/retry", h.RecoverMedia)
	r.GET("/chat/media-recovery/jobs", h.ListMediaRecoveryJobs)
	r.POST("/chat/media-recovery/audit", h.StartMediaAudit)
	r.GET("/chat/media-recovery/audit", h.GetMediaAudit)
	r.POST("/chat/media-recovery/audit/cancel", h.CancelMediaAudit)
	r.GET("/chat/media-recovery/archive", h.ArchiveChatMedia)
	r.GET("/chat/history/context", h.GetHistoryContext)
	r.GET("/chat/media-gallery", h.GetMediaGallery)
	r.GET("/chat/contact-info", h.ContactInfo)
	return r
}

func TestRecoverChatMediaReturnsBatchStatus(t *testing.T) {
	svc := &stubMediaRecoveryService{batch: &message_service.MediaBatchRecoveryResult{
		Status: message_service.MediaRecoveryPending, Total: 3, Recovered: 1, Pending: 2,
	}}
	req := httptest.NewRequest(http.MethodPost, "/chat/media/recover", strings.NewReader(`{"chat":"5511999999999@s.whatsapp.net","limit":25}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	newMediaRecoveryRouter(svc).ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", w.Code, w.Body.String())
	}
	if svc.batchChat != "5511999999999@s.whatsapp.net" || svc.batchLimit != 25 {
		t.Fatalf("batch request = chat %q limit %d", svc.batchChat, svc.batchLimit)
	}
	if !strings.Contains(w.Body.String(), `"pending":2`) || !strings.Contains(w.Body.String(), `"total":3`) {
		t.Fatalf("body = %s", w.Body.String())
	}
}

func TestRecoverChatMediaRequiresChat(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/chat/media/recover", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	newMediaRecoveryRouter(&stubMediaRecoveryService{}).ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body %s", w.Code, w.Body.String())
	}
}

func TestRecoverChatMediaMapsServiceError(t *testing.T) {
	svc := &stubMediaRecoveryService{batchErr: errors.New("boom")}
	req := httptest.NewRequest(http.MethodPost, "/chat/media/recover", strings.NewReader(`{"chat":"5511999999999@s.whatsapp.net"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	newMediaRecoveryRouter(svc).ServeHTTP(w, req)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, body %s", w.Code, w.Body.String())
	}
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

func TestMediaRecoveryJobsAuditAndArchiveRoutes(t *testing.T) {
	svc := &stubMediaRecoveryService{
		jobs:           []message_service.MediaRecoveryJob{{JobID: "job-1", ChatJid: "c1", Status: "pending"}},
		audit:          &message_service.MediaAuditState{Status: message_service.MediaAuditRunning, Totals: message_service.MediaAuditTotals{Total: 4}},
		archivePayload: "PK zip",
	}
	router := newMediaRecoveryRouter(svc)

	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/chat/media-recovery/jobs", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"job_id":"job-1"`) {
		t.Fatalf("jobs: %d %s", w.Code, w.Body.String())
	}

	req := httptest.NewRequest(http.MethodPost, "/chat/media-recovery/audit", strings.NewReader(`{"limit":15,"recover":false}`))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK || svc.auditOptions == nil || svc.auditOptions.Limit != 15 || svc.auditOptions.Recover == nil || *svc.auditOptions.Recover {
		t.Fatalf("audit start: %d %s options=%+v", w.Code, w.Body.String(), svc.auditOptions)
	}
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/chat/media-recovery/audit", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"total":4`) {
		t.Fatalf("audit get: %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/chat/media-recovery/audit/cancel", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"status":"cancelled"`) {
		t.Fatalf("audit cancel: %d %s", w.Code, w.Body.String())
	}

	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/chat/media-recovery/archive?chat=5511999999999%40s.whatsapp.net", nil))
	if w.Code != http.StatusOK || svc.archiveChat != "5511999999999@s.whatsapp.net" || w.Body.String() != "PK zip" {
		t.Fatalf("archive: %d body=%q chat=%q", w.Code, w.Body.String(), svc.archiveChat)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/zip" {
		t.Fatalf("content-type = %q", ct)
	}
	if cd := w.Header().Get("Content-Disposition"); !strings.Contains(cd, "wamux-media-") {
		t.Fatalf("content-disposition = %q", cd)
	}
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/chat/media-recovery/archive", nil))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("missing chat status = %d", w.Code)
	}
}

func TestMediaGalleryAndContactInfoRoutes(t *testing.T) {
	svc := &stubMediaRecoveryService{
		galleryPage: &message_service.HistoryPage{
			Messages:   []message_model.Message{{MessageID: "m1", MediaState: "unavailable"}},
			HasMore:    true,
			NextCursor: &message_service.HistoryCursor{Before: "2026-01-02 10:00:00", BeforeID: "uuid-1"},
		},
		contactInfo: &message_service.ContactInfoResult{
			Jid: "5511999999999@s.whatsapp.net", ChatJid: "5511999999999@s.whatsapp.net",
			Name: "Maria Silva", Phone: "5511999999999", Number: "5511999999999",
		},
	}
	router := newMediaRecoveryRouter(svc)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet,
		"/chat/media-gallery?chat=5511999999999%40s.whatsapp.net&limit=20&type=image&state=unavailable&sender=5511&from=2026-01-01&until=2026-01-03", nil))
	if w.Code != http.StatusOK || svc.galleryQuery == nil || svc.galleryQuery.Limit != 20 ||
		svc.galleryQuery.Type != "image" || svc.galleryQuery.State != "unavailable" ||
		svc.galleryQuery.Sender != "5511" || !strings.Contains(w.Body.String(), `"media_state":"unavailable"`) {
		t.Fatalf("gallery: %d %s query=%+v", w.Code, w.Body.String(), svc.galleryQuery)
	}
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/chat/media-gallery", nil))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("gallery missing chat = %d", w.Code)
	}
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/chat/contact-info?jid=5511999999999%40s.whatsapp.net", nil))
	if w.Code != http.StatusOK || svc.contactJid != "5511999999999@s.whatsapp.net" ||
		!strings.Contains(w.Body.String(), `"name":"Maria Silva"`) {
		t.Fatalf("contact info: %d %s jid=%q", w.Code, w.Body.String(), svc.contactJid)
	}
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/chat/contact-info", nil))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("contact missing jid = %d", w.Code)
	}
}

func TestGetHistoryContextRoute(t *testing.T) {
	svc := &stubMediaRecoveryService{
		contextResult: &message_service.HistoryContextResult{
			Messages:        []message_model.Message{{MessageID: "m1"}},
			TargetMessageID: "m1",
			HasNewer:        true,
		},
	}
	router := newMediaRecoveryRouter(svc)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/chat/history/context?chat=5511999999999%40s.whatsapp.net&message_id=m1&limit=30&direction=older", nil))
	if w.Code != http.StatusOK || svc.contextQuery == nil || svc.contextQuery.Limit != 30 || svc.contextQuery.MessageID != "m1" || svc.contextQuery.Direction != "older" {
		t.Fatalf("context: %d %s query=%+v", w.Code, w.Body.String(), svc.contextQuery)
	}
	if !strings.Contains(w.Body.String(), `"has_newer":true`) {
		t.Fatalf("body = %s", w.Body.String())
	}

	svc.contextErr = message_service.ErrMessageContextNotFound
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/chat/history/context?chat=c&message_id=missing", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("not found status = %d", w.Code)
	}
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/chat/history/context", nil))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("missing query status = %d", w.Code)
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
