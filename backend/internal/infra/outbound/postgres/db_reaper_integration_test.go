package postgres

import (
	"database/sql"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// reapDeadInstanceDevicesSQL — копия тела cron.schedule('reap-dead-instance-devices', ...)
// из InitPgCron. Если меняете SQL там — обновите и здесь, общего источника нет.
const reapDeadInstanceDevicesSQL = `
	UPDATE devices SET is_online = false, online_conn_id = NULL, online_instance_id = NULL
	WHERE online_instance_id IS NOT NULL
	  AND online_instance_id NOT IN (
	    SELECT id FROM instances WHERE last_seen_at > NOW() - INTERVAL '45 seconds'
	  )`

func TestReapDeadInstanceDevices_ClearsOnlyDeadInstanceOwner(t *testing.T) {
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
	if err := tx.QueryRow(`INSERT INTO users (email) VALUES ('reaper-test@example.com') RETURNING id`).Scan(&userID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	insertOnlineDevice := func(instanceID string) string {
		var id string
		if err := tx.QueryRow(
			`INSERT INTO devices (user_id, name, short_id, is_online, online_conn_id, online_instance_id)
			 VALUES ($1, 'test', UPPER(SUBSTR(REPLACE(gen_random_uuid()::text, '-', ''), 1, 8)), true, gen_random_uuid(), $2)
			 RETURNING id`,
			userID, instanceID,
		).Scan(&id); err != nil {
			t.Fatalf("insert device: %v", err)
		}
		return id
	}
	deadDevice := insertOnlineDevice("dead-instance")
	liveDevice := insertOnlineDevice("live-instance")
	if _, err := tx.Exec(`INSERT INTO instances (id, last_seen_at) VALUES ('live-instance', NOW())`); err != nil {
		t.Fatalf("seed live instance: %v", err)
	}

	if _, err := tx.Exec(reapDeadInstanceDevicesSQL); err != nil {
		t.Fatalf("reap: %v", err)
	}

	var deadOnline, liveOnline bool
	if err := tx.QueryRow(`SELECT is_online FROM devices WHERE id = $1`, deadDevice).Scan(&deadOnline); err != nil {
		t.Fatalf("read dead: %v", err)
	}
	if err := tx.QueryRow(`SELECT is_online FROM devices WHERE id = $1`, liveDevice).Scan(&liveOnline); err != nil {
		t.Fatalf("read live: %v", err)
	}
	if deadOnline {
		t.Fatal("device of dead instance must be reaped to is_online=false")
	}
	if !liveOnline {
		t.Fatal("device of live instance must stay untouched")
	}
}
