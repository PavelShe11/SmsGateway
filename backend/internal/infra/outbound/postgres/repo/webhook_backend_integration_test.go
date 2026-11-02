package repo

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/webhook"
	"github.com/PavelShe11/SmsGateway/backend/internal/service"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestWebhookBackend_QueueToHTTPPacketAcrossTwoSubscribers(t *testing.T) {
	f := newWHFixture(t, nil)
	key := []byte("e2e-key")
	type wireEvent struct {
		ID       uuid.UUID `json:"delivery_id"`
		Event    string    `json:"event"`
		CreateAt time.Time `json:"create_at"`
	}
	type wireGroup struct {
		Type   string      `json:"type"`
		ID     uuid.UUID   `json:"entity_id"`
		Events []wireEvent `json:"events"`
	}
	type wirePacket struct {
		Entities []wireGroup `json:"entities"`
	}
	received := make(chan uuid.UUID, 32)
	faults := make(chan string, 32)
	seen := map[uuid.UUID]bool{}
	var mu sync.Mutex
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			faults <- err.Error()
			w.WriteHeader(500)
			return
		}
		url := "http://" + r.Host + r.URL.Path
		secret := service.WebhookSigningSecret(key, f.owner, url)
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte(r.Header.Get("X-Webhook-Timestamp") + "."))
		mac.Write(raw)
		if r.Header.Get("X-Webhook-Signature") != "sha256="+hex.EncodeToString(mac.Sum(nil)) {
			faults <- "signature"
			w.WriteHeader(400)
			return
		}
		var body wirePacket
		if json.Unmarshal(raw, &body) != nil {
			faults <- "json"
			w.WriteHeader(400)
			return
		}
		n := 0
		for _, group := range body.Entities {
			if len(group.Events) != 2 || group.Events[0].Event != "sms:created" || group.Events[1].Event != "sms:status" {
				faults <- "order/group"
				w.WriteHeader(400)
				return
			}
			for _, e := range group.Events {
				n++
				mu.Lock()
				duplicate := seen[e.ID]
				seen[e.ID] = true
				mu.Unlock()
				if duplicate {
					faults <- "duplicate in healthy run"
				} else {
					received <- e.ID
				}
			}
		}
		if n < 1 || n > 20 {
			faults <- "batch limit"
			w.WriteHeader(400)
			return
		}
		w.WriteHeader(204)
	}))
	defer server.Close()
	a := f.hook([]string{"sms:created", "sms:status"}, true)
	b := f.hook([]string{"sms:created", "sms:status"}, true)
	f.exec(`UPDATE webhooks SET url=$2 WHERE id=$1`, a, server.URL+"/a")
	f.exec(`UPDATE webhooks SET url=$2 WHERE id=$1`, b, server.URL+"/b")
	for i := 0; i < 4; i++ {
		id := uuid.New()
		f.enqueue("sms:created", id, `{"status":"pending"}`)
		f.enqueue("sms:status", id, `{"status":"delivered"}`)
	}
	worker := webhook.NewWorker(f.queue(), server.Client(), key, zap.NewNop(), time.Second, 20, 4)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = worker.Close(ctx)
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for i := 0; i < 16; i++ {
		select {
		case <-received:
		case fault := <-faults:
			t.Fatal(fault)
		case <-ctx.Done():
			t.Fatal("packets not received")
		}
	}
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for f.count(`SELECT count(*) FROM webhook_deliveries WHERE delivered_at IS NOT NULL`) < 16 {
		select {
		case fault := <-faults:
			t.Fatal(fault)
		case <-ctx.Done():
			t.Fatal("results not committed")
		case <-ticker.C:
		}
	}
	if err := worker.Close(ctx); err != nil {
		t.Fatal(err)
	}
	whNeed(t, f.count(`SELECT count(*) FROM webhook_deliveries WHERE failed_at IS NOT NULL`) == 0, "healthy deliveries failed")
}
