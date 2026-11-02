package repo

import (
	"database/sql"
	"fmt"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type whFixture struct {
	t     *testing.T
	db    *sql.DB
	owner uuid.UUID
	tx    *postgres.TxManager
}

func newWHBaseFixture(t *testing.T, migrations []string, legacy func(*sql.DB)) *whFixture {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set: PostgreSQL integration skipped")
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	admin := stdlib.OpenDB(*cfg)
	schema := "wh_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err = admin.Exec(`CREATE SCHEMA ` + schema); err != nil {
		admin.Close()
		t.Fatal(err)
	}
	cfg = cfg.Copy()
	cfg.RuntimeParams["search_path"] = schema + ",public"
	db := stdlib.OpenDB(*cfg)
	db.SetMaxOpenConns(16)
	t.Cleanup(func() {
		db.Close()
		_, e := admin.Exec(`DROP SCHEMA ` + schema + ` CASCADE`)
		admin.Close()
		if e != nil {
			t.Errorf("cleanup schema: %v", e)
		}
	})
	if _, err = db.Exec(`CREATE TABLE users(id uuid PRIMARY KEY DEFAULT gen_random_uuid(), email text UNIQUE, created_at timestamptz DEFAULT now())`); err != nil {
		t.Fatal(err)
	}
	applyWHMigration(t, db, "000030_webhooks.up.sql")
	if legacy != nil {
		legacy(db)
	}
	for _, name := range migrations {
		applyWHMigration(t, db, name)
	}
	f := &whFixture{t: t, db: db, owner: uuid.New(), tx: postgres.NewTxManager(db)}
	f.exec(`INSERT INTO users(id,email) VALUES($1,$2)`, f.owner, f.owner.String()+"@test.local")
	return f
}
func applyWHMigration(t *testing.T, db *sql.DB, name string) {
	t.Helper()
	path := filepath.Join("..", "..", "..", "..", "..", "db", "migrations", name)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(string(raw)); err != nil {
		t.Fatalf("migration %s: %v", name, err)
	}
}
func (f *whFixture) exec(query string, args ...any) {
	f.t.Helper()
	if _, err := f.db.Exec(query, args...); err != nil {
		f.t.Fatal(err)
	}
}
func (f *whFixture) count(query string, args ...any) int {
	f.t.Helper()
	var n int
	if err := f.db.QueryRow(query, args...).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}
func (f *whFixture) hook(events []string, active bool) uuid.UUID {
	f.t.Helper()
	id := uuid.New()
	f.exec(`INSERT INTO webhooks(id,user_id,url,events,is_active) VALUES($1,$2,$3,$4,$5)`, id, f.owner, "https://"+id.String()+".example/h", events, active)
	return id
}
func (f *whFixture) enqueue(event string, id uuid.UUID, payload string) {
	f.t.Helper()
	f.exec(`SELECT enqueue_webhook_event($1,$2,$3,$4,$5::jsonb)`, f.owner, strings.SplitN(event, ":", 2)[0], id, event, payload)
}
func (f *whFixture) raw(hook, id uuid.UUID, event string, at time.Time) uuid.UUID {
	f.t.Helper()
	delivery := uuid.New()
	f.exec(`INSERT INTO webhook_deliveries(id,webhook_id,entity_type,entity_id,event,payload,create_at,next_attempt_at)
        VALUES($1,$2,$3,$4,$5,'{}',$6,$6)`, delivery, hook, strings.SplitN(event, ":", 2)[0], id, event, at)
	return delivery
}
func (f *whFixture) expire(ids ...uuid.UUID) {
	for _, id := range ids {
		f.exec(`UPDATE webhook_deliveries SET next_attempt_at=clock_timestamp()-interval '1 second' WHERE id=$1`, id)
	}
}
func (f *whFixture) onlyID(hook, id uuid.UUID, event string) uuid.UUID {
	f.t.Helper()
	var result uuid.UUID
	err := f.db.QueryRow(`SELECT id FROM webhook_deliveries WHERE webhook_id=$1 AND entity_id=$2 AND event=$3
        AND delivered_at IS NULL AND failed_at IS NULL AND lease_token IS NULL`, hook, id, event).Scan(&result)
	if err != nil {
		f.t.Fatal(err)
	}
	return result
}
func whPast() time.Time { return time.Now().UTC().Add(-time.Hour).Truncate(time.Microsecond) }
func whNeed(t *testing.T, condition bool, format string, args ...any) {
	t.Helper()
	if !condition {
		t.Fatal(fmt.Sprintf(format, args...))
	}
}
