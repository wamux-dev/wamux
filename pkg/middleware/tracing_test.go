package auth_middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/wamux-dev/wamux/pkg/applog"
)

func setupTracingTest(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()
	prevProvider := otel.GetTracerProvider()
	prevPropagator := otel.GetTextMapPropagator()
	sr := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(sr))
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{}))
	t.Cleanup(func() {
		_ = tp.Shutdown(t.Context())
		otel.SetTracerProvider(prevProvider)
		otel.SetTextMapPropagator(prevPropagator)
	})
	return sr
}

func TestTracingAttachesTraceIDsAndRecordsSpan(t *testing.T) {
	sr := setupTracingTest(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(Tracing())

	var traceID, requestID string
	r.GET("/t/:id", func(c *gin.Context) {
		corr := applog.CorrelationFromContext(c.Request.Context())
		traceID = corr.TraceID
		requestID = c.GetString("trace_id")
		c.Status(http.StatusCreated)
	})

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/t/42", nil))

	if traceID == "" || requestID != traceID {
		t.Fatalf("trace ids missing: ctx=%q gin=%q", traceID, requestID)
	}
	if !strings.HasPrefix(w.Header().Get("Traceparent"), "00-") {
		t.Fatalf("response traceparent missing: %q", w.Header().Get("Traceparent"))
	}

	spans := sr.Ended()
	if len(spans) != 1 {
		t.Fatalf("ended spans = %d, want 1", len(spans))
	}
	span := spans[0]
	if span.Name() != "GET /t/:id" {
		t.Fatalf("span name = %q", span.Name())
	}
	if span.SpanContext().TraceID().String() != traceID {
		t.Fatalf("span trace id mismatch")
	}
	// Status code stays unset for 2xx/4xx, which is valid.
	if span.Status().Code.String() != "Unset" {
		t.Fatalf("2xx span status = %v, want Unset", span.Status().Code)
	}
	foundStatus := false
	for _, a := range span.Attributes() {
		if string(a.Key) == "http.response.status_code" && a.Value.AsInt64() == http.StatusCreated {
			foundStatus = true
		}
	}
	if !foundStatus {
		t.Fatalf("span missing http.response.status_code=201: %+v", span.Attributes())
	}
}

func TestTracingHonoursInboundTraceparent(t *testing.T) {
	setupTracingTest(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(Tracing())
	r.GET("/x", func(c *gin.Context) {
		corr := applog.CorrelationFromContext(c.Request.Context())
		if !strings.HasPrefix(corr.TraceID, "4bf92f3577b34da6") {
			t.Errorf("inbound trace id not preserved: %q", corr.TraceID)
		}
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
}

func TestTracingMarks5xxAsError(t *testing.T) {
	sr := setupTracingTest(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(Tracing())
	r.GET("/boom", func(c *gin.Context) { c.Status(http.StatusInternalServerError) })

	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/boom", nil))
	spans := sr.Ended()
	if len(spans) != 1 {
		t.Fatalf("ended spans = %d", len(spans))
	}
	if spans[0].Status().Code.String() == "Unset" {
		t.Fatalf("5xx span status unset")
	}
}
