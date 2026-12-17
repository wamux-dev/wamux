// Package idempotency implements the Idempotency-Key contract for send
// requests. A retry of the same key and body replays the first response
// instead of sending a second WhatsApp message.
package idempotency

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	docmodels "github.com/wamux-dev/wamux/pkg/docmodels"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	logger_wrapper "github.com/wamux-dev/wamux/pkg/logger"
	message_model "github.com/wamux-dev/wamux/pkg/message/model"
)

// Keep docmodels referenced for swag's source parser.
var _ = docmodels.Envelope{}

const (
	KeyHeader       = "Idempotency-Key"
	OperationHeader = "X-Wamux-Operation-Id"

	StatePending   = "pending"
	StateSent      = "sent"
	StateFailed    = "failed"
	StateAmbiguous = "ambiguous"

	maxKeyLength      = 255
	maxRequestBody    = 64 << 20 // 64 MiB: enough for normal JSON media
	maxStoredResponse = 1 << 20  // 1 MiB
	// multipartMemory mirrors the upload guard: parts up to this size stay in
	// memory, larger files are spooled to the OS temp dir. Hashing streams the
	// spooled file, so a large upload is never read whole into memory here.
	multipartMemory = 32 << 20
)

// Store is the persistence slice the middleware needs. messageRepository
// implements it; tests provide a fake.
type Store interface {
	BeginSendOperation(ctx context.Context, instanceId, key, payloadHash string) (*message_model.SendOperation, bool, error)
	CompleteSendOperation(ctx context.Context, id, state string, statusCode int, response []byte, messageID, errText string) error
	GetSendOperation(ctx context.Context, instanceId, id string) (*message_model.SendOperation, error)
	ListSendOperations(ctx context.Context, instanceId, state string, limit int) ([]message_model.SendOperation, error)
	// GetMessageByIDForInstance is used to reconcile a pending send against the
	// row the async persistence path eventually wrote.
	GetMessageByIDForInstance(instanceId, messageID string) (*message_model.Message, error)
}

// Handler is the middleware and the operation-status endpoint.
type Handler struct {
	store  Store
	logger *logger_wrapper.LoggerManager
}

func New(store Store, logger *logger_wrapper.LoggerManager) *Handler {
	return &Handler{store: store, logger: logger}
}

// Middleware wraps a JSON or multipart send handler. Without an Idempotency-Key
// it is a no-op, so existing clients are unaffected. Multipart requests hash
// the form fields and each file's metadata/size/SHA-256 by streaming the spooled
// part, then inject the planned message id as the form's "id" field.
//
// Multipart routes must run their upload guard before this middleware, so the
// body cap and spool parse happen once and temp parts are cleaned by the guard.
func (h *Handler) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		key := strings.TrimSpace(c.GetHeader(KeyHeader))
		if key == "" {
			c.Next()
			return
		}
		if h.store == nil {
			c.Next()
			return
		}
		if len(key) > maxKeyLength {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "Idempotency-Key is too long"})
			return
		}

		contentType := c.ContentType()
		isJSON := strings.Contains(contentType, "application/json")
		isMultipart := strings.HasPrefix(contentType, "multipart/form-data")
		if !isJSON && !isMultipart {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
				"error": "Idempotency-Key is only supported for JSON and multipart/form-data requests",
			})
			return
		}

		var body []byte
		if isMultipart {
			if c.Request.MultipartForm == nil {
				if err := c.Request.ParseMultipartForm(multipartMemory); err != nil {
					var limit *http.MaxBytesError
					if errors.As(err, &limit) {
						c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{
							"error": "request body is too large for Idempotency-Key",
						})
						return
					}
					c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid multipart form"})
					return
				}
				defer func() {
					if c.Request.MultipartForm != nil {
						_ = c.Request.MultipartForm.RemoveAll()
					}
				}()
			}
		} else {
			var err error
			body, err = io.ReadAll(io.LimitReader(c.Request.Body, maxRequestBody+1))
			if err != nil {
				c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "could not read request body"})
				return
			}
			if len(body) > maxRequestBody {
				c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{
					"error": "request body is too large for Idempotency-Key",
				})
				return
			}
			c.Request.Body = io.NopCloser(bytes.NewReader(body))
		}

		var hash string
		if isMultipart {
			canonical, err := canonicalMultipart(c.Request.MultipartForm)
			if err != nil {
				h.log(c, "multipart hash failed: %v", err)
				c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "could not hash multipart upload"})
				return
			}
			hash = payloadHash(c.Request.Method, c.FullPath(), canonical)
		} else {
			hash = payloadHash(c.Request.Method, c.FullPath(), canonicalJSON(body))
		}

		instance, _ := c.MustGet("instance").(*instance_model.Instance)
		if instance == nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "not authorized"})
			return
		}

		op, created, err := h.store.BeginSendOperation(c.Request.Context(), instance.Id, key, hash)
		if err != nil {
			h.log(c, "begin failed: %v", err)
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "could not record idempotent operation"})
			return
		}
		if !created {
			if op.PayloadHash != hash {
				c.AbortWithStatusJSON(http.StatusConflict, gin.H{
					"error":        "Idempotency-Key was already used with a different request",
					"operation_id": op.Id,
				})
				return
			}
			if op.State == StatePending || op.State == StateAmbiguous {
				op = h.reconcile(c, op)
			}
			c.Header(OperationHeader, op.Id)
			switch op.State {
			case StatePending:
				c.AbortWithStatusJSON(http.StatusAccepted, gin.H{
					"status":       StatePending,
					"operation_id": op.Id,
				})
				return
			case StateAmbiguous:
				// The first attempt may have reached WhatsApp. Never replay it
				// as a success or run the handler again under the same key.
				c.AbortWithStatusJSON(http.StatusConflict, gin.H{
					"error":        "IDEMPOTENCY_OPERATION_AMBIGUOUS",
					"status":       StateAmbiguous,
					"operation_id": op.Id,
					"message":      "the original request may have been sent; check GET /send/operations/" + op.Id + " before retrying with a new Idempotency-Key",
				})
				return
			default:
				h.replay(c, op)
				c.Abort()
				return
			}
		}

		// Give the send a native id we already know. If the process dies after
		// this point, the pending operation can be checked against the row that
		// this id eventually produces.
		if isMultipart {
			injectMultipartField(c.Request, "id", op.PlannedMessageID)
		} else if injected, ok := injectMessageID(body, op.PlannedMessageID); ok {
			c.Request.Body = io.NopCloser(bytes.NewReader(injected))
			c.Request.ContentLength = int64(len(injected))
		}

		c.Header(OperationHeader, op.Id)
		writer := &captureWriter{ResponseWriter: c.Writer}
		c.Writer = writer
		c.Next()
		c.Writer = writer.ResponseWriter

		status := writer.Status()
		ctxErr := c.Request.Context().Err()
		state := stateForOutcome(status, ctxErr)
		response := writer.body.Bytes()
		if len(response) > maxStoredResponse {
			response = nil
		}
		errText := ""
		if state != StateSent {
			errText = truncate(string(response), 1024)
			if errText == "" && ctxErr != nil {
				errText = truncate(ctxErr.Error(), 1024)
			}
		}
		// Completion must survive a canceled/timed-out request context: that is
		// exactly the case where the operation has to be recorded as ambiguous.
		completeCtx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), 5*time.Second)
		defer cancel()
		if err := h.store.CompleteSendOperation(completeCtx, op.Id, state, status, response, messageIDOf(response), errText); err != nil {
			h.log(c, "complete failed: %v", err)
		}
	}
}

// stateForOutcome classifies the first response. A 408, any 5xx, or a request
// deadline means the message may already have left the server; recording it as
// failed would let a retry send a duplicate, so it is ambiguous instead.
func stateForOutcome(status int, ctxErr error) string {
	if status == http.StatusRequestTimeout || status >= http.StatusInternalServerError ||
		errors.Is(ctxErr, context.DeadlineExceeded) {
		return StateAmbiguous
	}
	if status >= http.StatusBadRequest {
		return StateFailed
	}
	return StateSent
}

// canonicalMultipart hashes form fields plus file metadata/size/content digest
// without loading file bodies into memory. Files are streamed from the
// multipart form, which the upload guard already spooled when large.
func canonicalMultipart(form *multipart.Form) ([]byte, error) {
	type fileDigest struct {
		Field    string `json:"field"`
		Filename string `json:"filename"`
		Size     int64  `json:"size"`
		SHA256   string `json:"sha256"`
	}
	fields := map[string][]string{}
	var files []fileDigest
	if form != nil {
		names := make([]string, 0, len(form.Value))
		for name := range form.Value {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			fields[name] = append([]string(nil), form.Value[name]...)
		}
		fileFields := make([]string, 0, len(form.File))
		for name := range form.File {
			fileFields = append(fileFields, name)
		}
		sort.Strings(fileFields)
		for _, field := range fileFields {
			for _, fh := range form.File[field] {
				f, err := fh.Open()
				if err != nil {
					return nil, err
				}
				h := sha256.New()
				n, copyErr := io.Copy(h, f)
				closeErr := f.Close()
				if copyErr != nil {
					return nil, copyErr
				}
				if closeErr != nil {
					return nil, closeErr
				}
				files = append(files, fileDigest{
					Field:    field,
					Filename: fh.Filename,
					Size:     n,
					SHA256:   hex.EncodeToString(h.Sum(nil)),
				})
			}
		}
	}
	return json.Marshal(struct {
		Fields map[string][]string `json:"fields"`
		Files  []fileDigest        `json:"files"`
	}{Fields: fields, Files: files})
}

// injectMultipartField sets a parsed multipart field so the handler's PostForm
// sees it. net/http fills Request.PostForm when it parses the form, so updating
// MultipartForm alone is not enough.
func injectMultipartField(req *http.Request, field, value string) bool {
	if req.MultipartForm == nil || value == "" {
		return false
	}
	if req.MultipartForm.Value == nil {
		req.MultipartForm.Value = url.Values{}
	}
	req.MultipartForm.Value[field] = []string{value}
	if req.PostForm == nil {
		req.PostForm = url.Values{}
	}
	req.PostForm[field] = []string{value}
	if req.Form != nil {
		req.Form.Set(field, value)
	}
	return true
}

func (h *Handler) replay(c *gin.Context, op *message_model.SendOperation) {
	if op.State == StateAmbiguous {
		c.JSON(http.StatusConflict, gin.H{
			"error":        "IDEMPOTENCY_OPERATION_AMBIGUOUS",
			"status":       StateAmbiguous,
			"operation_id": op.Id,
			"message":      "the original request may have been sent; check GET /send/operations/" + op.Id + " before retrying with a new Idempotency-Key",
		})
		return
	}
	status := op.StatusCode
	if status == 0 {
		status = http.StatusOK
	}
	if len(op.Response) == 0 {
		c.JSON(status, gin.H{"status": op.State, "operation_id": op.Id})
		return
	}
	c.Data(status, "application/json; charset=utf-8", op.Response)
}

// Operation serves GET /send/operations/:operationId, scoped to the
// authenticated instance.
// @Summary Get an idempotent send operation
// @Description Returns the state and result of a send made with an Idempotency-Key. state is pending, sent, failed or ambiguous; ambiguous means the request may have reached WhatsApp and must be reconciled before a new key is used.
// @Tags Send Message
// @Produce json
// @Param operationId path string true "Operation id"
// @Success 200 {object} docmodels.Envelope "operation"
// @Failure 404 {object} docmodels.ErrorResponse "Unknown operation"
// @Router /send/operations/{operationId} [get]
func (h *Handler) Operation(c *gin.Context) {
	instance, _ := c.MustGet("instance").(*instance_model.Instance)
	if instance == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "not authorized"})
		return
	}
	op, err := h.store.GetSendOperation(c.Request.Context(), instance.Id, c.Param("operationId"))
	if err != nil {
		h.log(c, "lookup failed: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not read operation"})
		return
	}
	if op == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "IDEMPOTENCY_OPERATION_NOT_FOUND"})
		return
	}
	op = h.reconcile(c, op)
	c.JSON(http.StatusOK, gin.H{
		"message": "success",
		"data": gin.H{
			"id":                 op.Id,
			"state":              op.State,
			"status_code":        op.StatusCode,
			"planned_message_id": op.PlannedMessageID,
			"message_id":         op.MessageID,
			"error":              op.Error,
			"created_at":         op.CreatedAt,
			"updated_at":         op.UpdatedAt,
			"idempotency_key":    op.IdempotencyKey,
		},
	})
}

// reconcile turns a pending or ambiguous operation into sent when the message
// with its planned native id is already in history. A read error or a missing
// row leaves the state unchanged: "not found yet" is not proof that nothing was
// sent (for ambiguous) or that it will never arrive (for pending).
func (h *Handler) reconcile(c *gin.Context, op *message_model.SendOperation) *message_model.SendOperation {
	if op == nil || (op.State != StatePending && op.State != StateAmbiguous) {
		return op
	}
	planned := op.PlannedMessageID
	if planned == "" {
		planned = op.MessageID
	}
	if planned == "" {
		return op
	}
	msg, err := h.store.GetMessageByIDForInstance(op.InstanceId, planned)
	if err != nil || msg == nil {
		return op
	}
	body, _ := json.Marshal(gin.H{
		"message":    "success",
		"reconciled": true,
		"data":       gin.H{"Info": gin.H{"ID": planned}},
	})
	if err := h.store.CompleteSendOperation(c.Request.Context(), op.Id, StateSent, http.StatusOK, body, planned, ""); err != nil {
		return op
	}
	op.State = StateSent
	op.StatusCode = http.StatusOK
	op.Response = body
	op.MessageID = planned
	op.Error = ""
	return op
}

// Operations lists this instance's idempotent sends, oldest first. Filter with
// ?state=pending after a restart to find requests whose outcome is unknown.
// @Summary List idempotent send operations
// @Description Lists this instance's Idempotency-Key records, oldest first.
// @Tags Send Message
// @Produce json
// @Param state query string false "pending, sent, failed or ambiguous"
// @Param limit query int false "Max records (default 50, max 500)"
// @Success 200 {object} docmodels.Envelope "operations"
// @Router /send/operations [get]
func (h *Handler) Operations(c *gin.Context) {
	instance, _ := c.MustGet("instance").(*instance_model.Instance)
	if instance == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "not authorized"})
		return
	}
	state := strings.TrimSpace(c.Query("state"))
	switch state {
	case "", StatePending, StateSent, StateFailed, StateAmbiguous:
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "state must be pending, sent, failed or ambiguous"})
		return
	}
	limit, _ := strconv.Atoi(c.Query("limit"))
	ops, err := h.store.ListSendOperations(c.Request.Context(), instance.Id, state, limit)
	if err != nil {
		h.log(c, "list failed: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not list operations"})
		return
	}
	for i := range ops {
		ops[i] = *h.reconcile(c, &ops[i])
	}
	c.JSON(http.StatusOK, gin.H{"message": "success", "data": ops})
}

// injectMessageID sets the body's "id" field to the planned native id. A JSON
// body that is not an object is left alone; the handler will reject it.
func injectMessageID(body []byte, id string) ([]byte, bool) {
	if id == "" {
		return body, false
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var value map[string]any
	if err := dec.Decode(&value); err != nil {
		return body, false
	}
	value["id"] = id
	out, err := json.Marshal(value)
	if err != nil {
		return body, false
	}
	return out, true
}

// canonicalJSON normalizes object key order and whitespace so a retry that is
// semantically identical hashes the same. Numbers keep their literal form via
// UseNumber; invalid or non-single-value JSON falls back to the raw bytes.
func canonicalJSON(body []byte) []byte {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return body
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return body
	}
	canonical, err := json.Marshal(value)
	if err != nil {
		return body
	}
	return canonical
}

func payloadHash(method, path string, body []byte) string {
	sum := sha256.New()
	sum.Write([]byte(method))
	sum.Write([]byte(" "))
	sum.Write([]byte(path))
	sum.Write([]byte("\n"))
	sum.Write(body)
	return hex.EncodeToString(sum.Sum(nil))
}

func messageIDOf(response []byte) string {
	if len(response) == 0 {
		return ""
	}
	var envelope struct {
		Data struct {
			Info struct {
				ID string `json:"ID"`
			} `json:"Info"`
		} `json:"data"`
	}
	if json.Unmarshal(response, &envelope) != nil {
		return ""
	}
	return envelope.Data.Info.ID
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}

func (h *Handler) log(c *gin.Context, format string, args ...any) {
	if h.logger == nil {
		return
	}
	instance, _ := c.MustGet("instance").(*instance_model.Instance)
	id := ""
	if instance != nil {
		id = instance.Id
	}
	h.logger.GetLogger(id).LogError("[%s] idempotency: "+format, append([]any{id}, args...)...)
}

// captureWriter records the response while forwarding it to the caller.
type captureWriter struct {
	gin.ResponseWriter
	status int
	body   bytes.Buffer
}

func (w *captureWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *captureWriter) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	if w.body.Len() < maxStoredResponse {
		room := maxStoredResponse - w.body.Len()
		if room > len(p) {
			room = len(p)
		}
		w.body.Write(p[:room])
	}
	return w.ResponseWriter.Write(p)
}

func (w *captureWriter) WriteString(s string) (int, error) {
	return w.Write([]byte(s))
}

func (w *captureWriter) Status() int {
	if w.status == 0 {
		return http.StatusOK
	}
	return w.status
}
