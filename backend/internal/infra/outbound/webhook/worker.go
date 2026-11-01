package webhook

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common/metrics"
	"github.com/PavelShe11/SmsGateway/backend/internal/service"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// retryDelays — пауза перед попыткой n+1 после провала попытки n. Последняя
// попытка провала не переносит: длина списка и есть потолок, после которого
// доставка признаётся проигранной.
var retryDelays = []time.Duration{
	time.Minute,
	5 * time.Minute,
	15 * time.Minute,
	time.Hour,
}

const (
	// ponytail: опрос тикером вместо LISTEN/NOTIFY. Секунда задержки для вебхука
	// незаметна, а слушатель означал бы выделенное соединение, роутер и разбор
	// кадров ради неё. Переходить на NOTIFY, если задержка станет измеримой целью.
	pollInterval = time.Second
	batchSize    = 20
)

type Delivery struct {
	ID         uuid.UUID // ID доставки: передаётся в X-Webhook-Delivery и сохраняется при повторах.
	WebhookID  uuid.UUID // ID настройки вебхука получателя (URL и подписанные события); передаётся в X-Webhook-Id.
	UserID     uuid.UUID // Владелец подписки; вместе с URL используется для формирования секрета подписи.
	URL        string    // Адрес получателя, на который отправляется POST.
	Event      string    // Тип события, например sms:status; передаётся в X-Webhook-Event.
	Payload    []byte    // JSON-тело запроса, по которому также рассчитывается подпись.
	OccurredAt time.Time // Время создания записи доставки; Unix-время передаётся в X-Webhook-Timestamp.
	Attempts   int32     // Номер текущей попытки: Claim увеличивает счётчик до отправки.
}

// DeliveryStore — очередь глазами воркера. Claim уже инкрементирует attempts:
// строка, взятая в работу и потерянная вместе с упавшим инстансом, не должна
// ретраиться вечно.
type DeliveryStore interface {
	Claim(ctx context.Context, limit int32) ([]Delivery, error)
	MarkDone(ctx context.Context, id uuid.UUID, status *int32) error
	Reschedule(ctx context.Context, id uuid.UUID, status *int32, retryIn time.Duration, giveUp bool) error
	TouchWebhook(ctx context.Context, webhookID uuid.UUID, status *int32) error
}

type Worker struct {
	store      DeliveryStore
	client     *http.Client
	signingKey []byte
	log        *zap.Logger

	cancel context.CancelFunc
	done   chan struct{}
}

func NewWorker(store DeliveryStore, client *http.Client, signingKey []byte, log *zap.Logger) *Worker {
	ctx, cancel := context.WithCancel(context.Background())
	w := &Worker{
		store:      store,
		client:     client,
		signingKey: signingKey,
		log:        log.Named("webhook-worker"),
		cancel:     cancel,
		done:       make(chan struct{}),
	}
	go w.run(ctx)
	return w
}

func (w *Worker) run(ctx context.Context) {
	defer close(w.done)
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			w.tick(ctx)
		case <-ctx.Done():
			return
		}
	}
}

func (w *Worker) tick(ctx context.Context) {
	deliveries, err := w.store.Claim(ctx, batchSize)
	if err != nil {
		w.log.Warn("claim webhook deliveries failed", zap.Error(err))
		return
	}
	for _, d := range deliveries {
		w.deliver(ctx, d)
	}
}

func (w *Worker) deliver(ctx context.Context, d Delivery) {
	start := time.Now()
	status, err := w.post(ctx, d)
	elapsed := time.Since(start).Seconds()

	// Отметка на вебхуке идёт в любом исходе: колонка «Последняя доставка»
	// показывает последнюю попытку, а не последний успех.
	if err := w.store.TouchWebhook(ctx, d.WebhookID, status); err != nil {
		w.log.Warn("touch webhook last delivery failed", zap.Error(err))
	}

	if err == nil && status != nil && *status >= 200 && *status < 300 {
		metrics.WebhookDeliveryDuration.WithLabelValues("success").Observe(elapsed)
		if err := w.store.MarkDone(ctx, d.ID, status); err != nil {
			w.log.Warn("mark webhook delivery done failed", zap.Error(err))
		}
		return
	}

	attempt := int(d.Attempts) // Claim уже инкрементировал: это номер только что сделанной попытки
	giveUp := attempt > len(retryDelays)
	result := "retry"
	if giveUp {
		result = "give_up"
	}
	metrics.WebhookDeliveryDuration.WithLabelValues(result).Observe(elapsed)
	retryIn := time.Duration(0)
	if !giveUp {
		retryIn = retryDelays[attempt-1]
	}
	if err := w.store.Reschedule(ctx, d.ID, status, retryIn, giveUp); err != nil {
		w.log.Warn("reschedule webhook delivery failed", zap.Error(err))
	}
	w.log.Info("webhook delivery attempt failed",
		zap.String("webhook_id", d.WebhookID.String()),
		zap.String("event", d.Event),
		zap.Int("attempt", attempt),
		zap.Bool("give_up", giveUp),
		zap.Error(err))
}

// post возвращает код ответа отдельно от ошибки: соединение, не состоявшееся
// вовсе, кода не имеет, и записывать в last_status_code нечего.
func (w *Worker) post(ctx context.Context, d Delivery) (*int32, error) {
	ts := strconv.FormatInt(d.OccurredAt.Unix(), 10)
	secret := service.WebhookSigningSecret(w.signingKey, d.UserID, d.URL)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.URL, bytes.NewReader(d.Payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "SmsGateway-Webhook/1")
	req.Header.Set("X-Webhook-Id", d.WebhookID.String())
	req.Header.Set("X-Webhook-Event", d.Event)
	req.Header.Set("X-Webhook-Delivery", d.ID.String())
	req.Header.Set("X-Webhook-Timestamp", ts)
	req.Header.Set("X-Webhook-Signature",
		service.SignWebhookPayload(secret, ts, d.Event, d.ID.String(), d.Payload))

	resp, err := w.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	// Тело ответа нам не нужно, но прочитать его до конца нужно: без этого
	// соединение не вернётся в пул и каждая доставка будет открывать новое.
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))

	code := int32(resp.StatusCode)
	return &code, nil
}

func (w *Worker) Close(context.Context) error {
	w.cancel()
	<-w.done
	return nil
}
