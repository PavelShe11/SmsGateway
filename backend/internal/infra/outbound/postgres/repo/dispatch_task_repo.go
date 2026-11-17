package repo

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common/telemetry"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/google/uuid"
)

// DispatchTaskRepo — очередь задач на проход. Вся логика состояний живёт в SQL
// (queries/dispatch_tasks.sql): между инстансами её удержит только база.
type DispatchTaskRepo struct {
	q *sqlcdb.Queries
}

func NewDispatchTaskRepo(db sqlcdb.DBTX) *DispatchTaskRepo {
	return &DispatchTaskRepo{q: sqlcdb.New(db)}
}

func (r *DispatchTaskRepo) Enqueue(ctx context.Context, userID uuid.UUID) error {
	tp := telemetry.TraceParent(ctx)
	return postgres.WrapUnavailable(r.q.EnqueueDispatchTask(ctx, sqlcdb.EnqueueDispatchTaskParams{
		UserID:      userID,
		Traceparent: sql.NullString{String: tp, Valid: tp != ""},
	}))
}

// Claim возвращает nil без ошибки, когда брать нечего: пустая очередь — штатный
// исход почти каждого тика, а не сбой.
func (r *DispatchTaskRepo) Claim(ctx context.Context, lease time.Duration) (*entity.DispatchTask, error) {
	row, err := r.q.ClaimDispatchTask(ctx, lease)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, postgres.WrapUnavailable(err)
	}
	return &entity.DispatchTask{
		ID:          row.ID,
		UserID:      row.UserID,
		Attempts:    row.Attempts,
		TraceParent: row.Traceparent.String,
	}, nil
}

func (r *DispatchTaskRepo) Complete(ctx context.Context, id uuid.UUID) error {
	return postgres.WrapUnavailable(r.q.CompleteDispatchTask(ctx, id))
}

func (r *DispatchTaskRepo) Fail(ctx context.Context, id uuid.UUID, lastError string, retryIn time.Duration) error {
	return postgres.WrapUnavailable(r.q.FailDispatchTask(ctx, sqlcdb.FailDispatchTaskParams{
		ID:        id,
		LastError: sql.NullString{String: lastError, Valid: true},
		RetryIn:   retryIn,
	}))
}

func (r *DispatchTaskRepo) EnqueueUndelivered(ctx context.Context) error {
	return postgres.WrapUnavailable(r.q.EnqueueUndeliveredDispatchTasks(ctx))
}
