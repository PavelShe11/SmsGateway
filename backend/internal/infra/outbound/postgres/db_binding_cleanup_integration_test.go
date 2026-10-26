package postgres

import (
	"database/sql"
	"os"
	"testing"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// cleanupBindingSessionsSQL — копия тела cron.schedule('cleanup-binding-sessions', ...) из
// InitPgCron. Если меняете SQL там — обновите и здесь, общего источника нет.
const cleanupBindingSessionsSQL = `
	DELETE FROM device_binding_sessions
	WHERE (bound_device_id IS NULL AND expires_at < NOW())
	   OR (bound_device_id IS NOT NULL AND expires_at < NOW() - INTERVAL '1 hour')`

func openCleanupTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set — integration test skipped")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// Непривязанные истёкшие уходят сразу, привязанные живут час после истечения, живые остаются.
func TestCleanupBindingSessions_KeepsBoundForAnHour(t *testing.T) {
	db := openCleanupTestDB(t)
	var userID, deviceID uuid.UUID
	if err := db.QueryRow(`INSERT INTO users (email) VALUES ($1) RETURNING id`,
		"bind-clean-"+uuid.NewString()+"@test.local").Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM users WHERE id = $1`, userID) })
	if err := db.QueryRow(`INSERT INTO devices (user_id, short_id)
		VALUES ($1, UPPER(SUBSTR(REPLACE(gen_random_uuid()::text, '-', ''), 1, 8))) RETURNING id`, userID).Scan(&deviceID); err != nil {
		t.Fatalf("seed device: %v", err)
	}

	insert := func(expires string, bound bool) uuid.UUID {
		var id uuid.UUID
		var dev any
		if bound {
			dev = deviceID
		}
		if err := db.QueryRow(`INSERT INTO device_binding_sessions (user_id, expires_at, bound_device_id)
			VALUES ($1, NOW() + $2::interval, $3) RETURNING id`, userID, expires, dev).Scan(&id); err != nil {
			t.Fatalf("seed session: %v", err)
		}
		return id
	}
	live := insert("10 minutes", false)
	expiredUnbound := insert("-1 minute", false)
	boundRecently := insert("-5 minutes", true)
	boundLongAgo := insert("-2 hours", true)

	if _, err := db.Exec(cleanupBindingSessionsSQL); err != nil {
		t.Fatalf("cleanup: %v", err)
	}

	exists := func(id uuid.UUID) bool {
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM device_binding_sessions WHERE id = $1`, id).Scan(&n); err != nil {
			t.Fatalf("count: %v", err)
		}
		return n == 1
	}
	for name, tc := range map[string]struct {
		id   uuid.UUID
		keep bool
	}{
		"live unbound":       {live, true},
		"expired unbound":    {expiredUnbound, false},
		"bound within hour":  {boundRecently, true},
		"bound long expired": {boundLongAgo, false},
	} {
		if got := exists(tc.id); got != tc.keep {
			t.Errorf("%s: exists=%v, want %v", name, got, tc.keep)
		}
	}
}

func TestInitPgCron_RegistersBindingSessionCleanup(t *testing.T) {
	db := openCleanupTestDB(t)
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM cron.job WHERE jobname = 'cleanup-binding-sessions'`).Scan(&n); err != nil {
		t.Fatalf("read cron.job: %v", err)
	}
	if n != 1 {
		t.Fatalf("cleanup-binding-sessions job registered %d times, want 1 (InitPgCron runs at backend start)", n)
	}
}
