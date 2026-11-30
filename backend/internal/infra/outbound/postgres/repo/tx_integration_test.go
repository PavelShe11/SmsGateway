package repo

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres"
	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// Записи через разные репозитории внутри одного Do — одна транзакция: ошибка после них
// откатывает всё разом.
func TestRepos_WritesInsideDoRollBackTogether(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set — integration test skipped")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	conn, tx := postgres.NewTxDB(db), postgres.NewTxManager(db)
	smsRepo, taskRepo := NewSmsRepo(conn), NewDispatchTaskRepo(conn)
	rollback := errors.New("rollback")
	var userID, smsID uuid.UUID
	// На случай, если откат не сработал: тест не должен оставлять строки в базе стенда.
	t.Cleanup(func() {
		_, _ = db.Exec(`DELETE FROM sms WHERE id = $1`, smsID)
		_, _ = db.Exec(`DELETE FROM users WHERE id = $1`, userID)
	})

	err = tx.Do(context.Background(), func(ctx context.Context) error {
		if err := conn.QueryRowContext(ctx,
			`INSERT INTO users (email) VALUES ($1) RETURNING id`, uuid.NewString()+"@test.local",
		).Scan(&userID); err != nil {
			return err
		}
		created, err := smsRepo.Create(ctx, &entity.Sms{
			UserID:                   userID,
			Message:                  "test",
			CorrespondentPhoneNumber: "+70000000000",
			Direction:                entity.SmsDirectionOutgoing,
			Status:                   entity.SmsStatusPending,
		})
		if err != nil {
			return err
		}
		smsID = created.ID
		if err := taskRepo.Enqueue(ctx, userID); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("writes inside Do must succeed up to the injected error, got %v", err)
	}

	var users, smsRows, tasks int
	if err := db.QueryRow(
		`SELECT (SELECT count(*) FROM users WHERE id = $1),
		        (SELECT count(*) FROM sms WHERE id = $2),
		        (SELECT count(*) FROM dispatch_tasks WHERE user_id = $1)`,
		userID, smsID,
	).Scan(&users, &smsRows, &tasks); err != nil {
		t.Fatalf("count after rollback: %v", err)
	}
	if users != 0 || smsRows != 0 || tasks != 0 {
		t.Fatalf("everything written inside Do must be rolled back, got users=%d sms=%d tasks=%d", users, smsRows, tasks)
	}
}
