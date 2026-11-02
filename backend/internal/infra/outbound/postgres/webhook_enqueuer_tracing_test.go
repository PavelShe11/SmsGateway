package postgres

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestWebhookTracing_EnqueueSpanExcludesPayload(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	old := otel.GetTracerProvider()
	otel.SetTracerProvider(provider)
	t.Cleanup(func() { otel.SetTracerProvider(old); _ = provider.Shutdown(context.Background()) })
	err := (&WebhookEnqueuer{}).enqueue(context.Background(), uuid.New(), "sms", uuid.New(), "sms:created", "SENSITIVE_SENTINEL")
	if err == nil {
		t.Fatal("expected missing transaction error")
	}
	spans := exporter.GetSpans()
	if len(spans) != 1 || spans[0].Name != "webhook.enqueue" {
		t.Fatalf("expected enqueue span, got %v", spans)
	}
	for _, a := range spans[0].Attributes {
		if strings.Contains(fmt.Sprint(a.Value.AsInterface()), "SENSITIVE_SENTINEL") {
			t.Fatal("payload leaked in trace attributes")
		}
	}
}
