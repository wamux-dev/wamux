package telemetry

import (
	"context"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
)

func TestInitDisabledInstallsPropagatorAndNoopShutdown(t *testing.T) {
	shutdown, err := Init(context.Background(), Config{Enabled: false})
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	if shutdown == nil {
		t.Fatal("shutdown is nil")
	}
	if err := shutdown(context.Background()); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
	p := otel.GetTextMapPropagator()
	if p == nil {
		t.Fatal("propagator not installed")
	}
	// Smoke: the composite propagator must be a fields-list propagator.
	var _ propagation.TextMapPropagator = p
	if len(p.Fields()) == 0 {
		t.Fatal("propagator has no fields")
	}
}
