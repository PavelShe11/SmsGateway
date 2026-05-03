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

type ApiKeyRepo struct {
	q *sqlcdb.Queries
}

func NewApiKeyRepo(db *sqlx.DB) *ApiKeyRepo {
	return &ApiKeyRepo{q: sqlcdb.New(db)}
}

func mapApiKey(row sqlcdb.ApiKey) *entity.ApiKey {
	return &entity.ApiKey{
		ID:        row.ID,
		UserID:    row.UserID,
		Name:      row.Name,
		KeyHash:   row.KeyHash,
		IsActive:  row.IsActive,
		CreatedAt: row.CreatedAt,
	}
}

func (r *ApiKeyRepo) FindByKeyHash(ctx context.Context, keyHash string) (*entity.ApiKey, error) {
	row, err := r.q.FindApiKeyByKeyHash(ctx, keyHash)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperr.ErrNotFound
		}
		return nil, err
	}
	return mapApiKey(row), nil
}

func (r *ApiKeyRepo) FindAllByUserID(ctx context.Context, userID uuid.UUID) ([]*entity.ApiKey, error) {
	rows, err := r.q.FindAllApiKeysByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	keys := make([]*entity.ApiKey, 0, len(rows))
	for _, row := range rows {
		keys = append(keys, mapApiKey(row))
	}
	return keys, nil
}
