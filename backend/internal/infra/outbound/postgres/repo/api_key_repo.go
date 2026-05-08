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
	k := &entity.ApiKey{
		ID:        row.ID,
		UserID:    row.UserID,
		Name:      row.Name,
		KeyHash:   row.KeyHash,
		IsActive:  row.IsActive,
		CreatedAt: row.CreatedAt,
	}
	if row.LastUsedAt.Valid {
		k.LastUsedAt = &row.LastUsedAt.Time
	}
	return k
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

func (r *ApiKeyRepo) Create(ctx context.Context, id, userID uuid.UUID, name, keyHash string) (*entity.ApiKey, error) {
	row, err := r.q.CreateApiKey(ctx, sqlcdb.CreateApiKeyParams{
		ID:      id,
		UserID:  userID,
		Name:    name,
		KeyHash: keyHash,
	})
	if err != nil {
		return nil, err
	}
	return mapApiKey(row), nil
}

func (r *ApiKeyRepo) SetActive(ctx context.Context, id, userID uuid.UUID, isActive bool) error {
	return r.q.UpdateApiKeyIsActive(ctx, sqlcdb.UpdateApiKeyIsActiveParams{
		IsActive: isActive,
		ID:       id,
		UserID:   userID,
	})
}

func (r *ApiKeyRepo) UpdateLastUsedAt(ctx context.Context, id uuid.UUID) error {
	return r.q.UpdateApiKeyLastUsedAt(ctx, id)
}

func (r *ApiKeyRepo) Delete(ctx context.Context, id, userID uuid.UUID) error {
	return r.q.DeleteApiKey(ctx, sqlcdb.DeleteApiKeyParams{
		ID:     id,
		UserID: userID,
	})
}
