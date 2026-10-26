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
	s := &entity.DeviceBindingSession{
		ID:        row.ID,
		UserID:    row.UserID,
		ExpiresAt: row.ExpiresAt,
		CreatedAt: row.CreatedAt,
	}
	if row.BoundDeviceID.Valid {
		s.BoundDeviceID = &row.BoundDeviceID.UUID
	}
	return s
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

// LockUnbound блокирует непривязанную сессию до конца транзакции. Привязанная или
// отсутствующая — ErrNotFound.
func (r *BindingSessionRepo) LockUnbound(ctx context.Context, id uuid.UUID) (*entity.DeviceBindingSession, error) {
	row, err := r.q.LockUnboundBindingSession(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperr.ErrNotFound
		}
		return nil, postgres.WrapUnavailable(err)
	}
	return mapBindingSession(row), nil
}

func (r *BindingSessionRepo) MarkBound(ctx context.Context, id, deviceID uuid.UUID) error {
	return postgres.WrapUnavailable(r.q.MarkBindingSessionBound(ctx, sqlcdb.MarkBindingSessionBoundParams{
		ID:            id,
		BoundDeviceID: uuid.NullUUID{UUID: deviceID, Valid: true},
	}))
}

// FindForUser — чужая и несуществующая сессии неразличимы: обе ErrNotFound.
func (r *BindingSessionRepo) FindForUser(ctx context.Context, id, userID uuid.UUID) (*entity.DeviceBindingSession, error) {
	row, err := r.q.FindBindingSessionForUser(ctx, sqlcdb.FindBindingSessionForUserParams{ID: id, UserID: userID})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperr.ErrNotFound
		}
		return nil, postgres.WrapUnavailable(err)
	}
	return mapBindingSession(row), nil
}
