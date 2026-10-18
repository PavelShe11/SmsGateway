package repo

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/google/uuid"
)

type BindingSessionRepo struct {
	q *sqlcdb.Queries
}

func NewBindingSessionRepo(db sqlcdb.DBTX) *BindingSessionRepo {
	return &BindingSessionRepo{q: sqlcdb.New(db)}
}

func mapBindingSession(row sqlcdb.DeviceBindingSession) *entity.DeviceBindingSession {
	return &entity.DeviceBindingSession{
		ID:        row.ID,
		UserID:    row.UserID,
		ExpiresAt: row.ExpiresAt,
		CreatedAt: row.CreatedAt,
	}
}

func (r *BindingSessionRepo) Create(ctx context.Context, userID uuid.UUID, expiresAt time.Time) (*entity.DeviceBindingSession, error) {
	row, err := r.q.CreateBindingSession(ctx, sqlcdb.CreateBindingSessionParams{
		UserID:    userID,
		ExpiresAt: expiresAt,
	})
	if err != nil {
		return nil, postgres.WrapUnavailable(err)
	}
	return mapBindingSession(row), nil
}

func (r *BindingSessionRepo) FindByID(ctx context.Context, id uuid.UUID) (*entity.DeviceBindingSession, error) {
	row, err := r.q.FindBindingSessionByID(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperr.ErrNotFound
		}
		return nil, postgres.WrapUnavailable(err)
	}
	return mapBindingSession(row), nil
}

func (r *BindingSessionRepo) Delete(ctx context.Context, id uuid.UUID) error {
	return postgres.WrapUnavailable(r.q.DeleteBindingSession(ctx, id))
}
