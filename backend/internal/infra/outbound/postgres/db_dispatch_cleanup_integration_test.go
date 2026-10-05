package postgres

import (
	"database/sql"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// cleanupDispatchTaskFailuresSQL — копия тела cron.schedule('cleanup-dispatch-task-failures', ...)
// из InitPgCron. Если меняете SQL там — обновите и здесь, общего источника нет.
const cleanupDispatchTaskFailuresSQL = `
	DELETE FROM dispatch_tasks
	WHERE status = 'failed' AND failed_at < NOW() - INTERVAL '7 days'`

// Чистится только старый журнал: свежая неудача ещё нужна для разбора, а задача,
// ждущая воркера, не журнал вовсе — сколько бы ей ни было.
func TestCleanupDispatchTaskFailures_RemovesOnlyOldFailed(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set — integration test skipped")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })

	var userID string
	if err := tx.QueryRow(
		`INSERT INTO users (email) VALUES (gen_random_uuid()::text || '@cleanup.test') RETURNING id`,
	).Scan(&userID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	insertTask := func(status, age string, failed bool) string {
		var id string
		if err := tx.QueryRow(
			`INSERT INTO dispatch_tasks (user_id, status, created_at, failed_at)
			 VALUES ($1, $2, NOW() - $3::interval, CASE WHEN $4 THEN NOW() - $3::interval END)
			 RETURNING id`,
			userID, status, age, failed,
		).Scan(&id); err != nil {
			t.Fatalf("insert %s task: %v", status, err)
		}
		return id
	}
	oldFailed := insertTask("failed", "8 days", true)
	freshFailed := insertTask("failed", "1 day", true)
	oldQueued := insertTask("queued", "8 days", false)

	if _, err := tx.Exec(cleanupDispatchTaskFailuresSQL); err != nil {
		t.Fatalf("cleanup: %v", err)
	}

	exists := func(id string) bool {
		var n int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM dispatch_tasks WHERE id = $1`, id).Scan(&n); err != nil {
			t.Fatalf("count: %v", err)
		}
		return n == 1
	}
	if exists(oldFailed) {
		t.Fatal("failed task older than 7 days must be removed")
	}
	if !exists(freshFailed) {
		t.Fatal("fresh failed task must stay in the journal")
	}
	if !exists(oldQueued) {
		t.Fatal("queued task must never be removed by the cleanup, whatever its age")
	}
}
