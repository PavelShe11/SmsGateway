package repo

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

// DispatchTaskRepo — очередь задач на проход. Вся логика состояний живёт в SQL
// (queries/dispatch_tasks.sql): между инстансами её удержит только база.
type DispatchTaskRepo struct {
	q *sqlcdb.Queries
}

func NewDispatchTaskRepo(db *sqlx.DB) *DispatchTaskRepo {
	return &DispatchTaskRepo{q: sqlcdb.New(db)}
}

func (r *DispatchTaskRepo) Enqueue(ctx context.Context, userID uuid.UUID) error {
	return r.q.EnqueueDispatchTask(ctx, userID)
}

// Claim возвращает nil без ошибки, когда брать нечего: пустая очередь — штатный
// исход почти каждого тика, а не сбой.
func (r *DispatchTaskRepo) Claim(ctx context.Context, lease time.Duration) (*entity.DispatchTask, error) {
	row, err := r.q.ClaimDispatchTask(ctx, lease)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &entity.DispatchTask{ID: row.ID, UserID: row.UserID, Attempts: row.Attempts}, nil
}

func (r *DispatchTaskRepo) Complete(ctx context.Context, id uuid.UUID) error {
	return r.q.CompleteDispatchTask(ctx, id)
}

func (r *DispatchTaskRepo) Fail(ctx context.Context, id uuid.UUID, lastError string, retryIn time.Duration) error {
	return r.q.FailDispatchTask(ctx, sqlcdb.FailDispatchTaskParams{
		ID:        id,
		LastError: sql.NullString{String: lastError, Valid: true},
		RetryIn:   retryIn,
	})
}
