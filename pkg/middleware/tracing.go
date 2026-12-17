package auth_middleware

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/wamux-dev/wamux/pkg/applog"
)

const tracerName = "github.com/wamux-dev/wamux/http"

// Tracing starts an OpenTelemetry server span per HTTP request. It extracts the
// inbound W3C traceparent, propagates trace_id/span_id into the request context
// (so applog/log lines carry them), echoes the trace context headers on the
// response, and records HTTP status and Gin errors on the span.
//
// With no TracerProvider configured (tracing disabled) the tracer is a no-op and
// no trace ids are attached; request_id correlation works independently.
func Tracing() gin.HandlerFunc {
	tracer := otel.Tracer(tracerName)
	propagator := otel.GetTextMapPropagator()
	return func(c *gin.Context) {
		ctx := propagator.Extract(c.Request.Context(), propagation.HeaderCarrier(c.Request.Header))

		route := c.FullPath()
		spanName := c.Request.Method
		if route != "" {
			spanName = c.Request.Method + " " + route
		}
		attrs := []attribute.KeyValue{
			attribute.String("http.request.method", c.Request.Method),
			attribute.String("url.path", c.Request.URL.Path),
		}
		if route != "" {
			attrs = append(attrs, attribute.String("http.route", route))
		}

		ctx, span := tracer.Start(ctx, spanName,
			trace.WithSpanKind(trace.SpanKindServer),
			trace.WithAttributes(attrs...),
		)
		defer span.End()

		if sc := span.SpanContext(); sc.IsValid() {
			ctx = applog.WithTraceIDs(ctx, sc.TraceID().String(), sc.SpanID().String())
			c.Set("trace_id", sc.TraceID().String())
			c.Set("span_id", sc.SpanID().String())
		}
		c.Request = c.Request.WithContext(ctx)
		propagator.Inject(ctx, propagation.HeaderCarrier(c.Writer.Header()))

		c.Next()

		status := c.Writer.Status()
		span.SetAttributes(attribute.Int("http.response.status_code", status))
		if len(c.Errors) > 0 {
			last := c.Errors.Last()
			span.RecordError(last)
			span.SetStatus(codes.Error, last.Error())
		} else if status >= http.StatusInternalServerError {
			span.SetStatus(codes.Error, fmt.Sprintf("HTTP %d", status))
		}
	}
}
