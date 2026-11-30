package webhook

import (
	"context"
	"fmt"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWebhookTracing_PacketSpansShareTraceAndExcludePayload(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	old := webhookTracer
	webhookTracer = provider.Tracer("webhook-test")
	t.Cleanup(func() { webhookTracer = old; _ = provider.Shutdown(context.Background()) })
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	defer server.Close()
	row := packetRow(server.URL)
	row.Payload = []byte(`{"error":"SENSITIVE_SENTINEL"}`)
	store := &packetStore{packets: [][]entity.WebhookDelivery{{row}}}
	packetWorker(store, server.Client()).attempt(context.Background())
	spans := exporter.GetSpans()
	names := map[string]bool{}
	if len(spans) == 0 {
		t.Fatal("no spans")
	}
	traceID := spans[0].SpanContext.TraceID()
	for _, span := range spans {
		names[span.Name] = true
		if span.SpanContext.TraceID() != traceID {
			t.Fatal("lost trace context")
		}
		for _, a := range span.Attributes {
			value := fmt.Sprint(a.Value.AsInterface())
			if strings.Contains(value, "SENSITIVE_SENTINEL") || strings.Contains(value, "whsec_") {
				t.Fatal("sensitive trace attribute")
			}
		}
	}
	for _, name := range []string{"webhook.attempt", "webhook.build_packet", "webhook.http"} {
		if !names[name] {
			t.Fatal("missing span " + name)
		}
	}
}
