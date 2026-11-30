package repo

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres"
	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func seedBindingFixture(t *testing.T, db *sql.DB) (userID, deviceID, sessionID uuid.UUID) {
	t.Helper()
	seed := func(query string, args ...any) uuid.UUID {
		var id uuid.UUID
		if err := db.QueryRow(query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
		return id
	}
	userID = seed(`INSERT INTO users (email) VALUES ($1) RETURNING id`, "bind-lock-"+uuid.NewString()+"@test.local")
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM users WHERE id = $1`, userID) })
	deviceID = seed(`INSERT INTO devices (user_id, short_id)
		VALUES ($1, substr(replace(gen_random_uuid()::text, '-', ''), 1, 8)) RETURNING id`, userID)
	sessionID = seed(`INSERT INTO device_binding_sessions (user_id, expires_at)
		VALUES ($1, NOW() + INTERVAL '10 minutes') RETURNING id`, userID)
	return userID, deviceID, sessionID
}

// Второе устройство с той же ссылкой ждёт коммита первого и после него не находит
// непривязанной сессии: на этом держится одноразовость без DELETE.
func TestBindingSessionRepo_LockUnbound_SecondCallerWaitsAndSeesBound(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set — integration test skipped")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	_, deviceID, sessionID := seedBindingFixture(t, db)
	txm, r := postgres.NewTxManager(db), NewBindingSessionRepo(postgres.NewTxDB(db))
	ctx := context.Background()

	holding, release := make(chan struct{}), make(chan struct{})
	firstDone, secondDone := make(chan error, 1), make(chan error, 1)
	go func() {
		firstDone <- txm.Do(ctx, func(ctx context.Context) error {
			if _, err := r.LockUnbound(ctx, sessionID); err != nil {
				return err
			}
			close(holding)
			<-release
			return r.MarkBound(ctx, sessionID, deviceID)
		})
	}()
	<-holding
	go func() {
		secondDone <- txm.Do(ctx, func(ctx context.Context) error {
			_, err := r.LockUnbound(ctx, sessionID)
			return err
		})
	}()

	select {
	case err := <-secondDone:
		t.Fatalf("second caller must wait for the first transaction, returned %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	close(release)
	if err := <-firstDone; err != nil {
		t.Fatalf("first bind: %v", err)
	}
	if err := <-secondDone; !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("second caller after commit = %v, want ErrNotFound", err)
	}
}
