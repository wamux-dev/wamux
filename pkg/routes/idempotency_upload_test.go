package routes

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/wamux-dev/wamux/pkg/idempotency"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	message_model "github.com/wamux-dev/wamux/pkg/message/model"
)

type uploadIdemStore struct {
	mu            sync.Mutex
	ops           map[string]*message_model.SendOperation
	beginCalls    int
	completeCalls int
}

func newUploadIdemStore() *uploadIdemStore {
	return &uploadIdemStore{ops: map[string]*message_model.SendOperation{}}
}

func (s *uploadIdemStore) BeginSendOperation(_ context.Context, instanceId, key, hash string) (*message_model.SendOperation, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.beginCalls++
	id := instanceId + ":" + key
	if op, ok := s.ops[id]; ok {
		return op, false, nil
	}
	op := &message_model.SendOperation{
		Id: id, InstanceId: instanceId, IdempotencyKey: key, PayloadHash: hash,
		State: idempotency.StatePending, PlannedMessageID: "planned-" + key,
	}
	s.ops[id] = op
	return op, true, nil
}

func (s *uploadIdemStore) CompleteSendOperation(_ context.Context, id, state string, status int, response []byte, messageID, errText string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.completeCalls++
	for _, op := range s.ops {
		if op.Id == id {
			op.State, op.StatusCode, op.Response, op.MessageID, op.Error = state, status, response, messageID, errText
		}
	}
	return nil
}

func (s *uploadIdemStore) GetSendOperation(_ context.Context, _, _ string) (*message_model.SendOperation, error) {
	return nil, nil
}

func (s *uploadIdemStore) ListSendOperations(_ context.Context, _, _ string, _ int) ([]message_model.SendOperation, error) {
	return nil, nil
}

func (s *uploadIdemStore) GetMessageByIDForInstance(_, _ string) (*message_model.Message, error) {
	return nil, nil
}

func multipartMediaRequest(t *testing.T, key string, size int) *http.Request {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	_ = w.WriteField("number", "5511999999999")
	_ = w.WriteField("type", "image")
	part, err := w.CreateFormFile("file", "a.bin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(bytes.Repeat([]byte{'x'}, size)); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
	req := httptest.NewRequest(http.MethodPost, "/send/media", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	if key != "" {
		req.Header.Set(idempotency.KeyHeader, key)
	}
	return req
}

func TestUploadGuardRunsBeforeMultipartIdempotency(t *testing.T) {
	store := newUploadIdemStore()
	h := idempotency.New(store, nil)
	r := &Routes{idempotency: h}

	var mu sync.Mutex
	handlerCalls := 0
	seenID := ""
	eng := gin.New()
	eng.Use(func(c *gin.Context) {
		c.Set("instance", &instance_model.Instance{Id: "inst-1"})
	})
	eng.POST("/send/media", r.withUploadIdempotency(uploadGuard(1000), func(c *gin.Context) {
		mu.Lock()
		handlerCalls++
		seenID = c.PostForm("id")
		mu.Unlock()
		file, err := c.FormFile("file")
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "file is required"})
			return
		}
		f, err := file.Open()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		defer f.Close()
		c.JSON(http.StatusOK, gin.H{"message": "success", "data": gin.H{"id": c.PostForm("id")}})
	})...)

	// Over the upload cap: the guard rejects before idempotency records anything.
	tooBig := httptest.NewRecorder()
	eng.ServeHTTP(tooBig, multipartMediaRequest(t, "big", 2000))
	if tooBig.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized status = %d body=%s", tooBig.Code, tooBig.Body)
	}
	if store.beginCalls != 0 {
		t.Fatalf("idempotency store was called %d times for a rejected upload, want 0", store.beginCalls)
	}

	// Valid upload: guard parses/spools once, idempotency hashes fields+file,
	// injects the planned id and the handler sees both field and file.
	first := httptest.NewRecorder()
	eng.ServeHTTP(first, multipartMediaRequest(t, "ok", 100))
	if first.Code != http.StatusOK {
		t.Fatalf("first status = %d body=%s", first.Code, first.Body)
	}
	mu.Lock()
	if handlerCalls != 1 || seenID != "planned-ok" {
		t.Fatalf("handler calls=%d seenID=%q", handlerCalls, seenID)
	}
	mu.Unlock()
	var firstBody map[string]any
	if err := json.Unmarshal(first.Body.Bytes(), &firstBody); err != nil {
		t.Fatal(err)
	}

	second := httptest.NewRecorder()
	eng.ServeHTTP(second, multipartMediaRequest(t, "ok", 100))
	if second.Code != http.StatusOK {
		t.Fatalf("second status = %d body=%s", second.Code, second.Body)
	}
	mu.Lock()
	if handlerCalls != 1 {
		t.Fatalf("handler ran %d times, want 1", handlerCalls)
	}
	mu.Unlock()
	if first.Body.String() != second.Body.String() {
		t.Fatalf("replay body differs: %s / %s", first.Body, second.Body)
	}
}
