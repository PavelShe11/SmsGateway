package signal

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"go.uber.org/zap"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// captureHandler — Handler, который просто отдаёт полученный сырой payload в канал.
type captureHandler struct{ got chan []byte }

func (h *captureHandler) Handle(_ context.Context, payload []byte) { h.got <- payload }

func newListenerTest(t *testing.T, channel string) (*sqlx.DB, *captureHandler, context.CancelFunc) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set — integration test skipped")
	}
	db, err := sqlx.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	h := &captureHandler{got: make(chan []byte, 4)}
	ctx, cancel := context.WithCancel(context.Background())
	go NewListener(dsn, channel, h, zap.NewNop()).Run(ctx)
	t.Cleanup(func() { cancel(); db.Close() })
	return db, h, cancel
}

func TestListener_DeliversRawPayloadOnArbitraryChannel(t *testing.T) {
	channel := "test_channel_" + strings.ReplaceAll(uuid.NewString(), "-", "_")
	db, h, _ := newListenerTest(t, channel)
	time.Sleep(200 * time.Millisecond) // дать LISTEN встать в сессии

	if _, err := db.Exec("SELECT pg_notify($1, $2)", channel, `{"ping":true}`); err != nil {
		t.Fatalf("notify: %v", err)
	}

	select {
	case payload := <-h.got:
		if string(payload) != `{"ping":true}` {
			t.Fatalf("got %s, want raw JSON passthrough", payload)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for notification")
	}
}

// Инстанс без слушателя внешне здоров и молча не доставляет SMS своим же устройствам —
// поэтому переподключение проверяется отдельно, а не считается «и так очевидным».
func TestListener_ReconnectsAfterConnectionLoss(t *testing.T) {
	channel := "test_channel_" + strings.ReplaceAll(uuid.NewString(), "-", "_")
	db, h, _ := newListenerTest(t, channel)
	time.Sleep(500 * time.Millisecond)

	if _, err := db.Exec(`SELECT pg_terminate_backend(pid) FROM pg_stat_activity
		WHERE query LIKE 'LISTEN %' AND pid <> pg_backend_pid()`); err != nil {
		t.Fatalf("terminate listener backend: %v", err)
	}

	// Дольше первого шага backoff (1s), но короче потолка.
	time.Sleep(3 * time.Second)
	if _, err := db.Exec("SELECT pg_notify($1, $2)", channel, `{"ping":true}`); err != nil {
		t.Fatalf("notify: %v", err)
	}

	select {
	case payload := <-h.got:
		if string(payload) != `{"ping":true}` {
			t.Fatalf("got %s after reconnect, want raw JSON passthrough", payload)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("signal was not delivered after reconnect")
	}
}
