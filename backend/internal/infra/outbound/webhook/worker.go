package webhook

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math/rand/v2"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common/metrics"
	"github.com/PavelShe11/SmsGateway/backend/internal/service"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
)

var retryDelays = [...]time.Duration{5 * time.Second, 15 * time.Second, 30 * time.Second, 60 * time.Second}
var webhookTracer = otel.Tracer("sms-gateway/webhook")

type DeliveryStore interface {
	Claim(context.Context, int32) ([]entity.WebhookDelivery, error)
	Complete(context.Context, []entity.WebhookDeliveryResult) error
}
type packetEvent struct {
	DeliveryID uuid.UUID       `json:"delivery_id"`
	Event      string          `json:"event"`
	CreateAt   time.Time       `json:"create_at"`
	Payload    json.RawMessage `json:"payload"`
}
type packetEntity struct {
	Type     string        `json:"type"`
	EntityID uuid.UUID     `json:"entity_id"`
	Events   []packetEvent `json:"events"`
}
type packet struct {
	Entities []packetEntity `json:"entities"`
}

func marshalPacket(rows []entity.WebhookDelivery) ([]byte, int, error) {
	type key struct {
		kind string
		id   uuid.UUID
	}
	indexes := map[key]int{}
	body := packet{Entities: make([]packetEntity, 0)}
	for _, d := range rows {
		k := key{d.EntityType, d.EntityID}
		i, found := indexes[k]
		if !found {
			i = len(body.Entities)
			indexes[k] = i
			body.Entities = append(body.Entities, packetEntity{Type: k.kind, EntityID: k.id, Events: make([]packetEvent, 0)})
		}
		body.Entities[i].Events = append(body.Entities[i].Events, packetEvent{d.ID, d.Event, d.CreateAt, d.Payload})
	}
	raw, err := json.Marshal(body)
	return raw, len(body.Entities), err
}
func retryDelay(attempt int32) time.Duration {
	if attempt < 1 || attempt > int32(len(retryDelays)) {
		return 0
	}
	return time.Duration(float64(retryDelays[attempt-1]) * (0.8 + rand.Float64()*0.4))
}

type Worker struct {
	store        DeliveryStore
	client       *http.Client
	signingKey   []byte
	log          *zap.Logger
	pollInterval time.Duration
	batchSize    int32
	cancel       context.CancelFunc
	done         chan struct{}
}

func NewWorker(store DeliveryStore, client *http.Client, signingKey []byte, log *zap.Logger, pollInterval time.Duration, batchSize int32, workerCount int) *Worker {
	if pollInterval <= 0 {
		pollInterval = time.Second
	}
	if batchSize < 1 {
		batchSize = 20
	}
	if workerCount < 1 {
		workerCount = 4
	}
	ctx, cancel := context.WithCancel(context.Background())
	w := &Worker{
		store:        store,
		client:       client,
		signingKey:   signingKey,
		log:          log.Named("webhook-worker"),
		pollInterval: pollInterval,
		batchSize:    batchSize,
		cancel:       cancel,
		done:         make(chan struct{}),
	}
	var wg sync.WaitGroup
	for i := 0; i < workerCount; i++ {
		wg.Go(func() {
			w.run(ctx)
		})
	}
	go func() {
		wg.Wait()
		close(w.done)
	}()
	return w
}
func (w *Worker) run(ctx context.Context) {
	for ctx.Err() == nil {
		if w.attempt(ctx) {
			continue
		}
		timer := time.NewTimer(w.pollInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}
func (w *Worker) attempt(ctx context.Context) bool {
	ctx, span := webhookTracer.Start(ctx, "webhook.attempt")
	defer span.End()

	rows, err := w.store.Claim(ctx, w.batchSize)
	if err != nil {
		w.recordAttemptError(span, err, "claim failed")
		w.log.Warn("claim webhook packet failed", zap.Error(err))
		return false
	}
	if len(rows) == 0 {
		return false
	}

	span.SetAttributes(attribute.Int("webhook.events", len(rows)))
	started := time.Now()
	body, groups, err := buildPacket(ctx, rows)
	span.SetAttributes(attribute.Int("webhook.entities", groups))
	var status *int32
	if err == nil {
		status, err = w.post(ctx, rows[0], body)
	}
	return w.finishAttempt(ctx, span, rows, status, err, started)
}

func buildPacket(ctx context.Context, rows []entity.WebhookDelivery) ([]byte, int, error) {
	_, span := webhookTracer.Start(ctx, "webhook.build_packet")
	defer span.End()

	body, groups, err := marshalPacket(rows)
	span.SetAttributes(attribute.Int("webhook.events", len(rows)), attribute.Int("webhook.entities", groups))
	if err != nil {
		span.RecordError(err)
	}
	return body, groups, err
}

func (w *Worker) finishAttempt(ctx context.Context, span trace.Span, rows []entity.WebhookDelivery, status *int32, err error, started time.Time) bool {
	success := err == nil && status != nil && *status >= 200 && *status < 300
	span.SetAttributes(attribute.Bool("webhook.success", success))
	if status != nil {
		span.SetAttributes(attribute.Int("http.response.status_code", int(*status)))
	}
	if err != nil {
		w.recordAttemptError(span, err, "delivery failed")
	}

	results := deliveryResults(rows, status, success)
	label := "retry"
	if success {
		label = "success"
	}
	metrics.WebhookBatchSize.Observe(float64(len(rows)))
	metrics.WebhookDeliveryDuration.WithLabelValues(label).Observe(time.Since(started).Seconds())
	w.completeAttempt(ctx, span, results)
	return true
}

func deliveryResults(rows []entity.WebhookDelivery, status *int32, success bool) []entity.WebhookDeliveryResult {
	results := make([]entity.WebhookDeliveryResult, 0, len(rows))
	label := "retry"
	if success {
		label = "success"
	}
	for _, d := range rows {
		results = append(results, entity.WebhookDeliveryResult{
			Delivery: d,
			Success:  success,
			Status:   status,
			RetryIn:  retryDelay(d.Attempts),
		})
		result := label
		if !success && d.Attempts >= 5 {
			result = "give_up"
		}
		metrics.WebhookEvents.WithLabelValues(result).Inc()
	}
	return results
}

func (w *Worker) completeAttempt(ctx context.Context, span trace.Span, results []entity.WebhookDeliveryResult) {
	// Отмена при shutdown не отменяет возможность сохранить результат.
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if finishErr := w.store.Complete(finishCtx, results); finishErr != nil {
		w.recordAttemptError(span, finishErr, "result failed")
		w.log.Warn("save webhook result failed", zap.Error(finishErr))
	}
}

func (w *Worker) recordAttemptError(span trace.Span, err error, message string) {
	span.RecordError(err)
	span.SetStatus(codes.Error, message)
}
func (w *Worker) post(ctx context.Context, d entity.WebhookDelivery, body []byte) (*int32, error) {
	ctx, span := webhookTracer.Start(ctx, "webhook.http")
	defer span.End()
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.URL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "SmsGateway-Webhook/1")
	req.Header.Set("X-Webhook-Id", d.WebhookID.String())
	req.Header.Set("X-Webhook-Timestamp", ts)
	secret := service.WebhookSigningSecret(w.signingKey, d.UserID, d.URL)
	req.Header.Set("X-Webhook-Signature", service.SignWebhookPayload(secret, ts, body))
	otel.GetTextMapPropagator().Inject(ctx, propagation.HeaderCarrier(req.Header))
	response, err := w.client.Do(req)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "http failed")
		return nil, err
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4<<10))
	status := int32(response.StatusCode)
	span.SetAttributes(attribute.Int("http.response.status_code", response.StatusCode))
	if status < 200 || status >= 300 {
		span.SetStatus(codes.Error, "consumer rejected packet")
	}
	return &status, nil
}
func (w *Worker) Close(ctx context.Context) error {
	w.cancel()
	select {
	case <-w.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
