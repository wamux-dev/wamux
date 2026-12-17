package auth_middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/wamux-dev/wamux/pkg/applog"
)

func newRequestIDRouter(t *testing.T, seen *string, seenStd *string) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(RequestID())
	r.GET("/x", func(c *gin.Context) {
		if seen != nil {
			*seen = RequestIDFromContext(c)
		}
		if seenStd != nil {
			*seenStd = RequestIDFromStdContext(c.Request.Context())
		}
		c.Status(http.StatusOK)
	})
	return r
}

func TestRequestIDGeneratedWhenAbsent(t *testing.T) {
	var ctxID, stdID string
	r := newRequestIDRouter(t, &ctxID, &stdID)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/x", nil))

	headerID := w.Header().Get(RequestIDHeader)
	if headerID == "" {
		t.Fatal("response header X-Request-ID is empty")
	}
	if _, err := uuid.Parse(headerID); err != nil {
		t.Fatalf("generated request id is not a UUID: %q (%v)", headerID, err)
	}
	if ctxID != headerID || stdID != headerID {
		t.Fatalf("ids diverge: header=%q ctx=%q std=%q", headerID, ctxID, stdID)
	}
}

func TestRequestIDAcceptsSafeInboundHeader(t *testing.T) {
	var ctxID string
	r := newRequestIDRouter(t, &ctxID, nil)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set(RequestIDHeader, "client-req_42.v1")
	r.ServeHTTP(w, req)

	if got := w.Header().Get(RequestIDHeader); got != "client-req_42.v1" {
		t.Fatalf("inbound id not echoed: %q", got)
	}
	if ctxID != "client-req_42.v1" {
		t.Fatalf("ctx id = %q", ctxID)
	}
}

func TestRequestIDReplacesInvalidOrOversizedHeader(t *testing.T) {
	cases := []string{
		"bad id with spaces",
		"line\nbreak",
		"<script>",
		strings.Repeat("a", maxRequestIDLen+1),
	}
	for _, in := range cases {
		r := newRequestIDRouter(t, nil, nil)
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/x", nil)
		req.Header.Set(RequestIDHeader, in)
		r.ServeHTTP(w, req)

		got := w.Header().Get(RequestIDHeader)
		if got == in || got == "" {
			t.Fatalf("invalid header %q was not replaced (got %q)", in, got)
		}
		if _, err := uuid.Parse(got); err != nil {
			t.Fatalf("replacement is not a UUID: %q", got)
		}
	}
}

func TestRequestIDCorrelationReachesApplog(t *testing.T) {
	r := newRequestIDRouter(t, nil, nil)
	r.GET("/corr", func(c *gin.Context) {
		corr := applog.CorrelationFromContext(c.Request.Context())
		if corr.RequestID == "" {
			t.Error("request_id missing from standard context")
		}
		c.Status(http.StatusOK)
	})

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/corr", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
}
