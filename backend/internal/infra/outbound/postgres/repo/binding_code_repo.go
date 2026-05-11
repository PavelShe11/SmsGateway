package repo

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

type BindingCodeRepo struct {
	q *sqlcdb.Queries
}

func NewBindingCodeRepo(db *sqlx.DB) *BindingCodeRepo {
	return &BindingCodeRepo{q: sqlcdb.New(db)}
}

func mapBindingCode(row sqlcdb.DeviceBindingCode) *entity.DeviceBindingCode {
	return &entity.DeviceBindingCode{
		ID:        row.ID,
		UserID:    row.UserID,
		Code:      row.Code,
		ExpiresAt: row.ExpiresAt,
		CreatedAt: row.CreatedAt,
	}
}

func (r *BindingCodeRepo) Create(ctx context.Context, userID uuid.UUID, code string, expiresAt time.Time) (*entity.DeviceBindingCode, error) {
	row, err := r.q.CreateBindingCode(ctx, sqlcdb.CreateBindingCodeParams{
		UserID:    userID,
		Code:      code,
		ExpiresAt: expiresAt,
	})
	if err != nil {
		return nil, err
	}
	return mapBindingCode(row), nil
}

func (r *BindingCodeRepo) FindByCode(ctx context.Context, code string) (*entity.DeviceBindingCode, error) {
	row, err := r.q.FindBindingCodeByCode(ctx, code)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperr.ErrNotFound
		}
		return nil, err
	}
	return mapBindingCode(row), nil
}

func (r *BindingCodeRepo) FindByID(ctx context.Context, id uuid.UUID) (*entity.DeviceBindingCode, error) {
	row, err := r.q.FindBindingCodeByID(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperr.ErrNotFound
		}
		return nil, err
	}
	return mapBindingCode(row), nil
}

func (r *BindingCodeRepo) Delete(ctx context.Context, id uuid.UUID) error {
	return r.q.DeleteBindingCode(ctx, id)
}
