package telemetry

import (
	"context"
	"testing"
)

func TestInitDisabledWhenUnset(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	p, err := Init(context.Background(), "glab-operator", "test")
	if err != nil {
		t.Fatalf("Init returned error: %v", err)
	}
	if p.Enabled {
		t.Fatalf("expected Enabled=false when OTEL_EXPORTER_OTLP_ENDPOINT is unset")
	}
	if err := p.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown returned error: %v", err)
	}
}
