package webhook

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/service"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type fakeStore struct {
	claimed     []Delivery
	done        []uuid.UUID
	rescheduled []struct {
		retryIn time.Duration
		giveUp  bool
	}
}

func (f *fakeStore) Claim(context.Context, int32) ([]Delivery, error) {
	out := f.claimed
	f.claimed = nil
	return out, nil
}
func (f *fakeStore) MarkDone(_ context.Context, id uuid.UUID, _ *int32) error {
	f.done = append(f.done, id)
	return nil
}
func (f *fakeStore) Reschedule(_ context.Context, _ uuid.UUID, _ *int32, retryIn time.Duration, giveUp bool) error {
	f.rescheduled = append(f.rescheduled, struct {
		retryIn time.Duration
		giveUp  bool
	}{retryIn, giveUp})
	return nil
}
func (f *fakeStore) TouchWebhook(context.Context, uuid.UUID, *int32) error { return nil }

func newTestWorker(store DeliveryStore) *Worker {
	// Без go run(): tick вызывается тестом напрямую, чтобы не ждать тикер.
	return &Worker{store: store, client: &http.Client{}, signingKey: []byte("k"), log: zap.NewNop()}
}

// Приёмник обязан получить все пять заголовков, а подпись — считаться по той же
// формуле, что описана в спецификации. Это ровно тот код, который интегратор
// повторит у себя.
func TestWorker_SendsSignedHeaders(t *testing.T) {
	var got http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	d := Delivery{
		ID: uuid.New(), WebhookID: uuid.New(), UserID: uuid.New(),
		URL: srv.URL, Event: "sms:status", Payload: []byte(`{"id":"x"}`),
		OccurredAt: time.Unix(1790249472, 0), Attempts: 1,
	}
	store := &fakeStore{}
	newTestWorker(store).deliver(context.Background(), d)

	if len(store.done) != 1 {
		t.Fatalf("2xx must mark the delivery done, got %+v", store)
	}
	for _, h := range []string{"X-Webhook-Id", "X-Webhook-Event", "X-Webhook-Delivery", "X-Webhook-Timestamp", "X-Webhook-Signature"} {
		if got.Get(h) == "" {
			t.Errorf("%s is missing", h)
		}
	}
	want := service.SignWebhookPayload(
		service.WebhookSigningSecret([]byte("k"), d.UserID, d.URL),
		got.Get("X-Webhook-Timestamp"), got.Get("X-Webhook-Event"), got.Get("X-Webhook-Delivery"), d.Payload)
	if got.Get("X-Webhook-Signature") != want {
		t.Fatalf("signature mismatch:\n got %s\nwant %s", got.Get("X-Webhook-Signature"), want)
	}
}

// Ретраи конечны: без потолка мёртвый URL собирал бы попытки вечно.
func TestWorker_RetriesThenGivesUp(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	store := &fakeStore{}
	worker := newTestWorker(store)
	base := Delivery{ID: uuid.New(), WebhookID: uuid.New(), UserID: uuid.New(), URL: srv.URL, Event: "sms:status", Payload: []byte(`{}`)}

	for attempt := int32(1); attempt <= int32(len(retryDelays))+1; attempt++ {
		d := base
		d.Attempts = attempt
		worker.deliver(context.Background(), d)
	}

	if len(store.done) != 0 {
		t.Fatal("503 must never count as delivered")
	}
	for i, r := range store.rescheduled {
		last := i == len(store.rescheduled)-1
		if r.giveUp != last {
			t.Errorf("attempt %d: giveUp=%v, want %v", i+1, r.giveUp, last)
		}
		if !last && r.retryIn != retryDelays[i] {
			t.Errorf("attempt %d: retryIn=%v, want %v", i+1, r.retryIn, retryDelays[i])
		}
	}
}
