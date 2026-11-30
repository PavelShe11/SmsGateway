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

type OtpRepo struct {
	q *sqlcdb.Queries
}

func NewOtpRepo(db sqlcdb.DBTX) *OtpRepo {
	return &OtpRepo{q: sqlcdb.New(db)}
}

func (r *OtpRepo) Create(ctx context.Context, userID uuid.UUID, codeHash string, expiresAt time.Time) (*entity.OtpSession, error) {
	row, err := r.q.CreateOtpSession(ctx, sqlcdb.CreateOtpSessionParams{
		UserID:    userID,
		CodeHash:  codeHash,
		ExpiresAt: expiresAt,
	})
	if err != nil {
		return nil, postgres.WrapUnavailable(err)
	}
	return &entity.OtpSession{ID: row.ID, UserID: row.UserID, CodeHash: row.CodeHash, ExpiresAt: row.ExpiresAt}, nil
}

func (r *OtpRepo) FindLatestByUserID(ctx context.Context, userID uuid.UUID) (*entity.OtpSession, error) {
	row, err := r.q.FindLatestOtpSessionByUserID(ctx, userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperr.ErrNotFound
		}
		return nil, postgres.WrapUnavailable(err)
	}
	return &entity.OtpSession{ID: row.ID, UserID: row.UserID, CodeHash: row.CodeHash, ExpiresAt: row.ExpiresAt}, nil
}

func (r *OtpRepo) DeleteByUserID(ctx context.Context, userID uuid.UUID) error {
	return postgres.WrapUnavailable(r.q.DeleteOtpSessionsByUserID(ctx, userID))
}

// ConsumeAttempt списывает попытку ввода кода и возвращает её номер.
// ErrNotFound — попытки исчерпаны или OTP уже удалён.
func (r *OtpRepo) ConsumeAttempt(ctx context.Context, id uuid.UUID, max int) (int, error) {
	n, err := r.q.ConsumeOtpAttempt(ctx, sqlcdb.ConsumeOtpAttemptParams{ID: id, Attempts: int32(max)})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, apperr.ErrNotFound
		}
		return 0, postgres.WrapUnavailable(err)
	}
	return int(n), nil
}

func (r *OtpRepo) DeleteByID(ctx context.Context, id uuid.UUID) error {
	return postgres.WrapUnavailable(r.q.DeleteOtpSessionByID(ctx, id))
}
