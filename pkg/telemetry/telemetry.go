// Package telemetry configures OpenTelemetry tracing for the process.
//
// It is opt-in (OTEL_TRACING_ENABLED=true): when disabled the global
// propagator is still installed so inbound W3C traceparent headers are
// extracted and trace ids can correlate logs, but no spans are exported and no
// exporter/network work happens.
package telemetry

import (
	"context"
	"fmt"
	"strings"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// Config controls the tracer provider. Endpoint accepts host:port or an
// http(s):// URL; plaintext (insecure) gRPC is used unless https:// is given.
type Config struct {
	Enabled     bool
	Endpoint    string
	ServiceName string
	Version     string
	// SampleRatio is 0..1; <=0 or >=1 samples every trace.
	SampleRatio float64
}

// Init sets the global W3C propagator and, when enabled, installs an OTLP/gRPC
// tracer provider. The returned shutdown function flushes pending spans; it is
// always non-nil.
func Init(ctx context.Context, cfg Config) (func(context.Context) error, error) {
	// W3C TraceContext + Baggage: always installed so traces propagate even
	// while export is off (and OTel log correlation can use the extracted id).
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))
	noop := func(context.Context) error { return nil }
	if !cfg.Enabled {
		return noop, nil
	}

	serviceName := cfg.ServiceName
	if serviceName == "" {
		serviceName = "wamux"
	}
	endpoint := strings.TrimSpace(cfg.Endpoint)
	if endpoint == "" {
		endpoint = "localhost:4317"
	}
	insecure := true
	switch {
	case strings.HasPrefix(endpoint, "https://"):
		insecure = false
		endpoint = strings.TrimPrefix(endpoint, "https://")
	case strings.HasPrefix(endpoint, "http://"):
		endpoint = strings.TrimPrefix(endpoint, "http://")
	}

	opts := []otlptracegrpc.Option{otlptracegrpc.WithEndpoint(endpoint)}
	if insecure {
		opts = append(opts, otlptracegrpc.WithInsecure())
	}
	exporter, err := otlptracegrpc.New(ctx, opts...)
	if err != nil {
		return noop, fmt.Errorf("otel otlp exporter: %w", err)
	}

	res := resource.NewWithAttributes(
		"",
		attribute.String("service.name", serviceName),
		attribute.String("service.version", cfg.Version),
	)
	if merged, merr := resource.Merge(resource.Default(), res); merr == nil {
		res = merged
	}

	sampler := sdktrace.ParentBased(sdktrace.AlwaysSample())
	if cfg.SampleRatio > 0 && cfg.SampleRatio < 1 {
		sampler = sdktrace.ParentBased(sdktrace.TraceIDRatioBased(cfg.SampleRatio))
	}

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sampler),
	)
	otel.SetTracerProvider(tp)
	return tp.Shutdown, nil
}
