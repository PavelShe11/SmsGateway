package signal

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"go.uber.org/zap"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// captureHandler — Handler, который просто отдаёт полученный сигнал в канал.
type captureHandler struct{ got chan postgres.SignalPayload }

func (h *captureHandler) Handle(_ context.Context, p postgres.SignalPayload) { h.got <- p }

func newListenerTest(t *testing.T) (*sqlx.DB, *captureHandler, context.CancelFunc) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set — integration test skipped")
	}
	db, err := sqlx.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	h := &captureHandler{got: make(chan postgres.SignalPayload, 4)}
	ctx, cancel := context.WithCancel(context.Background())
	go NewListener(dsn, h, zap.NewNop()).Run(ctx)
	t.Cleanup(func() { cancel(); db.Close() })
	return db, h, cancel
}

func waitSignal(t *testing.T, h *captureHandler) postgres.SignalPayload {
	t.Helper()
	select {
	case p := <-h.got:
		return p
	case <-time.After(5 * time.Second):
		t.Fatal("signal was not delivered")
		return postgres.SignalPayload{}
	}
}

func TestListener_DeliversPublishedSignal(t *testing.T) {
	db, h, _ := newListenerTest(t)
	pub := postgres.NewSignalPublisher(db)
	deviceID := uuid.New()

	// Слушателю нужно время встать в LISTEN до первой публикации: пока подписки нет,
	// NOTIFY уходит в никуда — это свойство механизма, а не флейк теста.
	time.Sleep(500 * time.Millisecond)
	if err := pub.Publish(context.Background(), "kick", deviceID); err != nil {
		t.Fatalf("publish: %v", err)
	}

	got := waitSignal(t, h)
	if got.Kind != "kick" || got.DeviceID != deviceID {
		t.Fatalf("got %+v, want kick/%s", got, deviceID)
	}
}

// Инстанс без слушателя внешне здоров и молча не доставляет SMS своим же устройствам —
// поэтому переподключение проверяется отдельно, а не считается «и так очевидным».
func TestListener_ReconnectsAfterConnectionLoss(t *testing.T) {
	db, h, _ := newListenerTest(t)
	pub := postgres.NewSignalPublisher(db)
	time.Sleep(500 * time.Millisecond)

	if _, err := db.Exec(`SELECT pg_terminate_backend(pid) FROM pg_stat_activity
		WHERE query LIKE 'LISTEN %' AND pid <> pg_backend_pid()`); err != nil {
		t.Fatalf("terminate listener backend: %v", err)
	}

	deviceID := uuid.New()
	// Дольше первого шага backoff (1s), но короче потолка.
	time.Sleep(3 * time.Second)
	if err := pub.Publish(context.Background(), "reconnect", deviceID); err != nil {
		t.Fatalf("publish: %v", err)
	}
	if got := waitSignal(t, h); got.DeviceID != deviceID {
		t.Fatalf("got %+v after reconnect, want %s", got, deviceID)
	}
}
