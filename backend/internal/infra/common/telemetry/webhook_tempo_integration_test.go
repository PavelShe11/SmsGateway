package telemetry

import (
	"context"
	"go.opentelemetry.io/otel"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestWebhookTempo_ExportsAndCanReadTrace(t *testing.T) {
	ingest, query := os.Getenv("TEST_OTLP_HTTP_ENDPOINT"), os.Getenv("TEST_TEMPO_HTTP_ENDPOINT")
	if ingest == "" || query == "" {
		t.Skip("TEST_OTLP_HTTP_ENDPOINT/TEST_TEMPO_HTTP_ENDPOINT not set: live Tempo check skipped")
	}
	previous := otel.GetTracerProvider()
	propagator := otel.GetTextMapPropagator()
	t.Cleanup(func() { otel.SetTracerProvider(previous); otel.SetTextMapPropagator(propagator) })
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", ingest)
	t.Setenv("OTEL_TRACES_SAMPLER", "always_on")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	shutdown, err := InitTracing(ctx, ingest, "webhook-backend-test")
	if err != nil {
		t.Fatal(err)
	}
	traceCtx, root := otel.Tracer("webhook-tempo-test").Start(ctx, "webhook.tempo_probe")
	_, child := otel.Tracer("webhook-tempo-test").Start(traceCtx, "webhook.tempo_probe_child")
	child.End()
	id := root.SpanContext().TraceID().String()
	root.End()
	if err = shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Timeout: 2 * time.Second}
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		request, e := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(query, "/")+"/api/traces/"+id, nil)
		if e != nil {
			t.Fatal(e)
		}
		request.Header.Set("Accept", "application/json")
		response, e := client.Do(request)
		if e == nil {
			raw, readErr := io.ReadAll(response.Body)
			response.Body.Close()
			if readErr == nil && response.StatusCode == 200 && strings.Contains(string(raw), "webhook.tempo_probe_child") {
				return
			}
		}
		select {
		case <-ctx.Done():
			t.Fatalf("trace %s not readable from Tempo: %v", id, ctx.Err())
		case <-ticker.C:
		}
	}
}
