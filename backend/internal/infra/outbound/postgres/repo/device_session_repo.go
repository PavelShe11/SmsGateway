package repo

import (
	"context"
	"database/sql"
	"errors"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

type DeviceSessionRepo struct {
	q *sqlcdb.Queries
}

func NewDeviceSessionRepo(db *sqlx.DB) *DeviceSessionRepo {
	return &DeviceSessionRepo{q: sqlcdb.New(db)}
}

func mapDeviceSession(row sqlcdb.DeviceSession) *entity.DeviceSession {
	return &entity.DeviceSession{
		ID:        row.ID,
		DeviceID:  row.DeviceID,
		UserID:    row.UserID,
		TokenHash: row.TokenHash,
		CreatedAt: row.CreatedAt,
	}
}

func (r *DeviceSessionRepo) Upsert(ctx context.Context, deviceID, userID uuid.UUID, tokenHash string) (*entity.DeviceSession, error) {
	row, err := r.q.UpsertDeviceSession(ctx, sqlcdb.UpsertDeviceSessionParams{
		DeviceID: deviceID, UserID: userID, TokenHash: tokenHash,
	})
	if err != nil {
		return nil, err
	}
	return mapDeviceSession(row), nil
}

func (r *DeviceSessionRepo) FindByTokenHash(ctx context.Context, tokenHash string) (*entity.DeviceSession, error) {
	row, err := r.q.FindDeviceSessionByTokenHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperr.ErrNotFound
		}
		return nil, err
	}
	return mapDeviceSession(row), nil
}

func (r *DeviceSessionRepo) FindByDeviceAndUser(ctx context.Context, deviceID, userID uuid.UUID) (*entity.DeviceSession, error) {
	row, err := r.q.FindDeviceSessionByDeviceAndUser(ctx, sqlcdb.FindDeviceSessionByDeviceAndUserParams{
		DeviceID: deviceID, UserID: userID,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperr.ErrNotFound
		}
		return nil, err
	}
	return mapDeviceSession(row), nil
}
