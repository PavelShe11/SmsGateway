package repo

import (
	"context"
	"database/sql"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestApiKeyLastUsed_SQLInterval(t *testing.T) {
	_, tx := newTestTx(t)
	userID := insertUser(t, tx)
	q := sqlcdb.New(tx)
	ctx := context.Background()
	for _, age := range []string{"NULL", "1 hour", "3 hours 59 minutes 59 seconds", "4 hours", "5 hours"} {
		t.Run(age, func(t *testing.T) {
			id := uuid.New()
			if _, err := q.CreateApiKey(ctx, sqlcdb.CreateApiKeyParams{
				ID: id, UserID: userID, Name: "last-used", KeyHash: id.String(),
			}); err != nil {
				t.Fatal(err)
			}
			if age != "NULL" {
				if _, err := tx.ExecContext(ctx,
					"UPDATE api_keys SET last_used_at = NOW() - $1::interval WHERE id = $2", age, id); err != nil {
					t.Fatal(err)
				}
			}
			var before sql.NullTime
			if err := tx.QueryRowContext(ctx, "SELECT last_used_at FROM api_keys WHERE id = $1", id).Scan(&before); err != nil {
				t.Fatal(err)
			}
			if err := q.UpdateApiKeyLastUsedAt(ctx, id); err != nil {
				t.Fatal(err)
			}
			var after, now time.Time
			if err := tx.QueryRowContext(ctx, "SELECT last_used_at, NOW() FROM api_keys WHERE id = $1", id).Scan(&after, &now); err != nil {
				t.Fatal(err)
			}
			stale := age == "NULL" || age == "4 hours" || age == "5 hours"
			if stale && !after.Equal(now) {
				t.Fatalf("stale timestamp not refreshed: %v", after)
			}
			if !stale && !after.Equal(before.Time) {
				t.Fatal("fresh timestamp was changed")
			}
		})
	}
}

// Обёртка только для теста: считаем записи, включая отсутствие записи при WHERE=false.
type countedApiKeyDB struct {
	*sql.DB
	affected atomic.Int64
}

func (db *countedApiKeyDB) ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error) {
	result, err := db.DB.ExecContext(ctx, query, args...)
	if err == nil {
		n, countErr := result.RowsAffected()
		if countErr != nil {
			return nil, countErr
		}
		db.affected.Add(n)
	}
	return result, err
}

func TestApiKeyLastUsed_ConcurrentUpdatesWriteOnce(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(8)
	fixture, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer fixture.Rollback()
	userID := insertUser(t, fixture)
	id := uuid.New()
	if _, err := sqlcdb.New(fixture).CreateApiKey(ctx, sqlcdb.CreateApiKeyParams{
		ID: id, UserID: userID, Name: "concurrent-last-used", KeyHash: id.String(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := fixture.Commit(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		if _, err := db.ExecContext(cleanupCtx, "DELETE FROM users WHERE id = $1", userID); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	}()

	counted := &countedApiKeyDB{DB: db}
	q := sqlcdb.New(counted)
	start := make(chan struct{})
	errs := make(chan error, 16)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs <- q.UpdateApiKeyLastUsedAt(ctx, id)
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if got := counted.affected.Load(); got != 1 {
		t.Fatalf("changed rows = %d, want exactly 1", got)
	}
}
