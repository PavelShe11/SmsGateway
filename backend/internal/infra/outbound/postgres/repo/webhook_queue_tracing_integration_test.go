package repo

import (
	"context"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"testing"
)

func TestWebhookTracing_ClaimAndResultInheritAttemptContext(t *testing.T) {
	f := newWHFixture(t, nil)
	f.hook([]string{"sms:status"}, true)
	f.enqueue("sms:status", uuid.New(), `{}`)
	exporter := tracetest.NewInMemoryExporter()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	old := queueTracer
	queueTracer = provider.Tracer("queue-test")
	t.Cleanup(func() { queueTracer = old; _ = provider.Shutdown(context.Background()) })
	ctx, root := provider.Tracer("test").Start(context.Background(), "attempt")
	rows, err := f.queue().Claim(ctx, 20)
	if err != nil {
		t.Fatal(err)
	}
	code := int32(204)
	results := []entity.WebhookDeliveryResult{{Delivery: rows[0], Success: true, Status: &code}}
	if err = f.queue().Complete(ctx, results); err != nil {
		t.Fatal(err)
	}
	root.End()
	names := map[string]bool{}
	for _, span := range exporter.GetSpans() {
		names[span.Name] = true
		if span.SpanContext.TraceID() != root.SpanContext().TraceID() {
			t.Fatal("queue lost trace context")
		}
	}
	if !names["webhook.claim"] || !names["webhook.complete_group"] {
		t.Fatal("missing queue spans")
	}
}
