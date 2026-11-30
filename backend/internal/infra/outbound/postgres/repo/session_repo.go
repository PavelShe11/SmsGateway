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

type SessionRepo struct {
	q *sqlcdb.Queries
}

func NewSessionRepo(db sqlcdb.DBTX) *SessionRepo {
	return &SessionRepo{q: sqlcdb.New(db)}
}

func (r *SessionRepo) Create(ctx context.Context, userID uuid.UUID, tokenHash string, expiresAt time.Time) (*entity.Session, error) {
	row, err := r.q.CreateSession(ctx, sqlcdb.CreateSessionParams{
		UserID:    userID,
		TokenHash: tokenHash,
		ExpiresAt: expiresAt,
	})
	if err != nil {
		return nil, postgres.WrapUnavailable(err)
	}
	return &entity.Session{ID: row.ID, UserID: row.UserID, TokenHash: row.TokenHash, ExpiresAt: row.ExpiresAt}, nil
}

func (r *SessionRepo) FindByTokenHash(ctx context.Context, tokenHash string) (*entity.Session, error) {
	row, err := r.q.FindSessionByTokenHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperr.ErrNotFound
		}
		return nil, postgres.WrapUnavailable(err)
	}
	return &entity.Session{ID: row.ID, UserID: row.UserID, TokenHash: row.TokenHash, ExpiresAt: row.ExpiresAt}, nil
}

func (r *SessionRepo) UpdateExpiry(ctx context.Context, id uuid.UUID, expiresAt time.Time) error {
	return postgres.WrapUnavailable(r.q.UpdateSessionExpiry(ctx, sqlcdb.UpdateSessionExpiryParams{ID: id, ExpiresAt: expiresAt}))
}

func (r *SessionRepo) DeleteByID(ctx context.Context, id uuid.UUID) error {
	return postgres.WrapUnavailable(r.q.DeleteSessionByID(ctx, id))
}
