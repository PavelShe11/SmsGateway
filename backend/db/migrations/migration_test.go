package migrations_test

import (
	"database/sql"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func openTestDB(t *testing.T) *sql.DB {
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

func TestQueueCapacity_CheckRejectsOutOfRange(t *testing.T) {
	db := openTestDB(t)

	for _, capacity := range []int{0, -1, 201} {
		tx, err := db.Begin()
		if err != nil {
			t.Fatalf("begin: %v", err)
		}
		_, err = tx.Exec(
			`INSERT INTO devices (name, short_id, queue_capacity) VALUES ('t', 'TEST01', $1)`,
			capacity,
		)
		if err == nil {
			t.Fatalf("queue_capacity=%d must be rejected by CHECK", capacity)
		}
		_ = tx.Rollback()
	}
}

func TestQueueCapacity_DefaultIs30(t *testing.T) {
	db := openTestDB(t)
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	var capacity int
	if err := tx.QueryRow(
		`INSERT INTO devices (name, short_id) VALUES ('t', 'TEST02') RETURNING queue_capacity`,
	).Scan(&capacity); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if capacity != 30 {
		t.Fatalf("default queue_capacity must be 30, got %d", capacity)
	}
}
