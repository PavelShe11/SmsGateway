package webhook

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/service"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type packetStore struct {
	mu                    sync.Mutex
	packets               [][]entity.WebhookDelivery
	results               [][]entity.WebhookDeliveryResult
	claimErr, completeErr error
	canceledComplete      bool
}

func (s *packetStore) Claim(ctx context.Context, limit int32) ([]entity.WebhookDelivery, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.claimErr != nil {
		return nil, s.claimErr
	}
	if len(s.packets) == 0 {
		return nil, nil
	}
	out := s.packets[0]
	s.packets = s.packets[1:]
	return out, nil
}
func (s *packetStore) Complete(ctx context.Context, r []entity.WebhookDeliveryResult) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.canceledComplete = s.canceledComplete || ctx.Err() != nil
	s.results = append(s.results, append([]entity.WebhookDeliveryResult(nil), r...))
	return s.completeErr
}
func packetRow(url string) entity.WebhookDelivery {
	return entity.WebhookDelivery{ID: uuid.New(), WebhookID: uuid.New(), UserID: uuid.New(), URL: url,
		EntityType: "sms", EntityID: uuid.New(), Event: "sms:status", Payload: json.RawMessage(`{"status":"delivered"}`),
		CreateAt: time.Date(2020, 1, 1, 0, 0, 0, 123456000, time.UTC), Attempts: 1, Token: uuid.New()}
}
func packetWorker(store DeliveryStore, client *http.Client) *Worker {
	return &Worker{store: store, client: client, signingKey: []byte("test-key"), log: zap.NewNop()}
}
func need(t *testing.T, ok bool, message string) {
	t.Helper()
	if !ok {
		t.Fatal(message)
	}
}
func TestWorker_PacketContractHeadersAndIndependentSignature(t *testing.T) {
	type received struct {
		header http.Header
		body   []byte
	}
	got := make(chan received, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		got <- received{r.Header.Clone(), raw}
		w.WriteHeader(204)
	}))
	defer server.Close()
	a := packetRow(server.URL)
	a.Event = "sms:created"
	b := a
	b.ID = uuid.New()
	b.Event = "sms:status"
	b.CreateAt = a.CreateAt.Add(time.Second)
	c := a
	c.ID = uuid.New()
	c.EntityID = uuid.New()
	c.EntityType = "device"
	c.Event = "device:register"
	c.Payload = json.RawMessage(`{"name":"gateway"}`)
	store := &packetStore{packets: [][]entity.WebhookDelivery{{a, b, c}}}
	before := time.Now().Unix()
	need(t, packetWorker(store, server.Client()).attempt(context.Background()), "packet not attempted")
	receivedPacket := <-got
	for _, name := range []string{"Content-Type", "User-Agent", "X-Webhook-Id", "X-Webhook-Timestamp", "X-Webhook-Signature"} {
		need(t, receivedPacket.header.Get(name) != "", "missing "+name)
	}
	need(t, receivedPacket.header.Get("X-Webhook-Event") == "" && receivedPacket.header.Get("X-Webhook-Delivery") == "", "old single-event headers leaked")
	ts, err := strconv.ParseInt(receivedPacket.header.Get("X-Webhook-Timestamp"), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	need(t, ts >= before && ts <= time.Now().Unix(), "request timestamp must be current, not event timestamp")
	secret := service.WebhookSigningSecret([]byte("test-key"), a.UserID, a.URL)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(receivedPacket.header.Get("X-Webhook-Timestamp") + "."))
	mac.Write(receivedPacket.body)
	need(t, receivedPacket.header.Get("X-Webhook-Signature") == "sha256="+hex.EncodeToString(mac.Sum(nil)), "signature does not cover exact raw body")
	var body struct {
		Entities []struct {
			Type   string                       `json:"type"`
			ID     uuid.UUID                    `json:"entity_id"`
			Events []map[string]json.RawMessage `json:"events"`
		} `json:"entities"`
	}
	if err = json.Unmarshal(receivedPacket.body, &body); err != nil {
		t.Fatal(err)
	}
	need(t, len(body.Entities) == 2 && len(body.Entities[0].Events) == 2, "events not grouped by entity")
	for _, g := range body.Entities {
		for _, e := range g.Events {
			for _, key := range []string{"delivery_id", "event", "create_at", "payload"} {
				_, ok := e[key]
				need(t, ok, "missing event field "+key)
			}
			_, hasOldID := e["id"]
			_, hasOldType := e["type"]
			need(t, !hasOldID && !hasOldType, "old event keys used")
		}
	}
	need(t, len(store.results) == 1 && len(store.results[0]) == 3, "2xx must confirm all events")
	for _, r := range store.results[0] {
		need(t, r.Success && r.Status != nil && *r.Status == 204, "event not successful")
	}
}
func TestWorker_SingleEventUsesEnvelopeAndNoKiBLimit(t *testing.T) {
	row := packetRow("https://example.test")
	row.Payload = json.RawMessage(`{"error":"` + strings.Repeat("x", 300*1024) + `"}`)
	raw, groups, err := marshalPacket([]entity.WebhookDelivery{row})
	if err != nil {
		t.Fatal(err)
	}
	need(t, groups == 1 && len(raw) > 256*1024, "body unexpectedly limited in KiB")
	var root map[string]json.RawMessage
	if err = json.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}
	_, ok := root["entities"]
	need(t, ok, "single event lacks packet envelope")
}
func TestWorker_All2xxConfirmAndOtherResponsesRetry(t *testing.T) {
	for _, status := range []int{200, 201, 202, 204, 299, 300, 301, 400, 401, 409, 429, 500, 503} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) }))
			defer server.Close()
			row := packetRow(server.URL)
			last := row
			last.ID = uuid.New()
			last.EntityID = uuid.New()
			last.Attempts = 5
			store := &packetStore{packets: [][]entity.WebhookDelivery{{row, last}}}
			packetWorker(store, server.Client()).attempt(context.Background())
			need(t, len(store.results) == 1 && len(store.results[0]) == 2, "result lost")
			for _, result := range store.results[0] {
				need(t, result.Success == (status >= 200 && status < 300), "wrong success rule")
			}
			if status < 200 || status >= 300 {
				need(t, store.results[0][0].RetryIn >= 4*time.Second && store.results[0][0].RetryIn <= 6*time.Second, "first retry outside jitter range")
				need(t, store.results[0][1].RetryIn == 0, "fifth attempt must not schedule sixth")
			}
		})
	}
}

type packetRoundTrip func(*http.Request) (*http.Response, error)

func (f packetRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestWorker_TransportFailureRetriesWithoutStatusAndClaimFailureSendsNothing(t *testing.T) {
	calls := 0
	client := &http.Client{Transport: packetRoundTrip(func(*http.Request) (*http.Response, error) { calls++; return nil, errors.New("network down") })}
	row := packetRow("https://example.test")
	store := &packetStore{packets: [][]entity.WebhookDelivery{{row}}}
	packetWorker(store, client).attempt(context.Background())
	need(t, calls == 1 && len(store.results) == 1, "network error lost event")
	need(t, !store.results[0][0].Success && store.results[0][0].Status == nil, "network error became HTTP success/status")
	store = &packetStore{claimErr: errors.New("db down")}
	need(t, !packetWorker(store, client).attempt(context.Background()), "claim failure should idle")
	need(t, calls == 1 && len(store.results) == 0, "HTTP sent after failed claim")
}
func TestWorker_RetryDelayBudgetAndJitterBounds(t *testing.T) {
	bases := []time.Duration{5 * time.Second, 15 * time.Second, 30 * time.Second, 60 * time.Second}
	for i, base := range bases {
		for sample := 0; sample < 100; sample++ {
			got := retryDelay(int32(i + 1))
			need(t, got >= base*8/10 && got <= base*12/10, "backoff outside agreed range")
		}
	}
	for _, attempt := range []int32{-1, 0, 5, 6, 100} {
		need(t, retryDelay(attempt) == 0, "out-of-budget attempt scheduled")
	}
}
func TestWorker_PoolHasExactlyFourAndShutdownWaits(t *testing.T) {
	started := make(chan struct{}, 8)
	completed := make(chan struct{}, 8)
	release := make(chan struct{})
	var active, maximum atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := active.Add(1)
		defer active.Add(-1)
		for old := maximum.Load(); n > old; old = maximum.Load() {
			if maximum.CompareAndSwap(old, n) {
				break
			}
		}
		started <- struct{}{}
		<-release
		w.WriteHeader(204)
		completed <- struct{}{}
	}))
	defer server.Close()
	store := &packetStore{}
	for i := 0; i < 8; i++ {
		store.packets = append(store.packets, []entity.WebhookDelivery{packetRow(server.URL)})
	}
	worker := NewWorker(store, server.Client(), []byte("key"), zap.NewNop(), time.Second, 20, 4)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = worker.Close(ctx)
	})
	deadline := time.NewTimer(3 * time.Second)
	defer deadline.Stop()
	for i := 0; i < 4; i++ {
		select {
		case <-started:
		case <-deadline.C:
			close(release)
			t.Fatal("four concurrent requests did not start")
		}
	}
	need(t, active.Load() == 4, "pool did not start four requests")
	close(release)
	for i := 0; i < 8; i++ {
		select {
		case <-completed:
		case <-deadline.C:
			t.Fatal("packets did not finish")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := worker.Close(ctx); err != nil {
		t.Fatal(err)
	}
	need(t, maximum.Load() == 4, "concurrency exceeded four")
	store.mu.Lock()
	defer store.mu.Unlock()
	need(t, len(store.results) == 8 && !store.canceledComplete, "shutdown lost/cancelled results")
}
func TestWorker_CanceledHTTPStillPersistsResultWithFreshContext(t *testing.T) {
	started := make(chan struct{})
	client := &http.Client{Transport: packetRoundTrip(func(r *http.Request) (*http.Response, error) {
		close(started)
		<-r.Context().Done()
		return nil, r.Context().Err()
	})}
	store := &packetStore{packets: [][]entity.WebhookDelivery{{packetRow("https://example.test")}}}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { packetWorker(store, client).attempt(ctx); close(done) }()
	<-started
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("cancel did not stop attempt")
	}
	need(t, len(store.results) == 1 && !store.canceledComplete, "result context inherited cancellation")
}

func TestWorker_TimeoutDoesNotPromiseCancellationOfConsumerWork(t *testing.T) {
	started, applied := make(chan struct{}), make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
		close(applied)
		w.WriteHeader(204)
	}))
	defer server.Close()
	defer unblock()
	client := server.Client()
	client.Timeout = 20 * time.Millisecond
	store := &packetStore{packets: [][]entity.WebhookDelivery{{packetRow(server.URL)}}}
	done := make(chan struct{})
	go func() { packetWorker(store, client).attempt(context.Background()); close(done) }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("consumer did not start")
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("HTTP timeout not respected")
	}
	need(t, len(store.results) == 1 && !store.results[0][0].Success, "timeout must schedule failure, not success")
	unblock()
	select {
	case <-applied:
	case <-time.After(time.Second):
		t.Fatal("test consumer should be able to finish after timeout")
	}
}

type deadlineStore struct {
	started chan struct{}
	release chan struct{}
}

func (s *deadlineStore) Claim(context.Context, int32) ([]entity.WebhookDelivery, error) {
	s.started <- struct{}{}
	<-s.release
	return nil, nil
}
func (s *deadlineStore) Complete(context.Context, []entity.WebhookDeliveryResult) error { return nil }
func TestWorker_CloseHonorsDeadlineAndEventuallyStopsAllGoroutines(t *testing.T) {
	store := &deadlineStore{started: make(chan struct{}, 4), release: make(chan struct{})}
	worker := NewWorker(store, &http.Client{}, []byte("key"), zap.NewNop(), time.Second, 20, 4)
	var once sync.Once
	release := func() { once.Do(func() { close(store.release) }) }
	defer release()
	for i := 0; i < 4; i++ {
		select {
		case <-store.started:
		case <-time.After(time.Second):
			t.Fatal("claim worker did not start")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := worker.Close(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Close must honour deadline: %v", err)
	}
	release()
	select {
	case <-worker.done:
	case <-time.After(time.Second):
		t.Fatal("worker goroutines did not stop")
	}
}
