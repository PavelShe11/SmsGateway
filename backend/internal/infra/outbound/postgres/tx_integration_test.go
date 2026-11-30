package postgres

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// Запрос через TxDB с контекстом из Do идёт в открытой транзакции: свою вставку он видит,
// а соседнее соединение пула — нет. Ошибка из fn откатывает вставку.
func TestTxDB_RoutesQueriesIntoTransactionFromContext(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set — integration test skipped")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	tx, conn := NewTxManager(db), NewTxDB(db)
	email := "txdb-" + uuid.NewString() + "@test.local"
	// На случай, если откат не сработал: тест не должен оставлять строку в базе стенда.
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM users WHERE email = $1`, email) })
	const countByEmail = `SELECT count(*) FROM users WHERE email = $1`
	rollback := errors.New("rollback")

	if InTx(context.Background()) {
		t.Fatal("plain context must not report an open transaction")
	}

	err = tx.Do(context.Background(), func(ctx context.Context) error {
		if !InTx(ctx) {
			t.Error("context inside Do must report an open transaction")
		}
		if _, err := conn.ExecContext(ctx, `INSERT INTO users (email) VALUES ($1)`, email); err != nil {
			return err
		}
		var inside, outside int
		if err := conn.QueryRowContext(ctx, countByEmail, email).Scan(&inside); err != nil {
			return err
		}
		if err := db.QueryRowContext(context.Background(), countByEmail, email).Scan(&outside); err != nil {
			return err
		}
		if inside != 1 {
			t.Errorf("query with the transaction context must see its own insert, got %d rows", inside)
		}
		if outside != 0 {
			t.Errorf("insert must stay invisible outside the transaction until commit, got %d rows", outside)
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("Do must return the error from fn as is, got %v", err)
	}

	var after int
	if err := conn.QueryRowContext(context.Background(), countByEmail, email).Scan(&after); err != nil {
		t.Fatalf("count after rollback: %v", err)
	}
	if after != 0 {
		t.Fatalf("error from fn must roll the insert back, got %d rows", after)
	}
}
