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

type UserRepo struct {
	q *sqlcdb.Queries
}

func NewUserRepo(db *sqlx.DB) *UserRepo {
	return &UserRepo{q: sqlcdb.New(db)}
}

func (r *UserRepo) FindByEmail(ctx context.Context, email string) (*entity.User, error) {
	row, err := r.q.FindUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperr.ErrNotFound
		}
		return nil, err
	}
	return &entity.User{ID: row.ID, Email: row.Email, CreatedAt: row.CreatedAt}, nil
}

func (r *UserRepo) Create(ctx context.Context, email string) (*entity.User, error) {
	row, err := r.q.CreateUser(ctx, email)
	if err != nil {
		return nil, err
	}
	return &entity.User{ID: row.ID, Email: row.Email, CreatedAt: row.CreatedAt}, nil
}

func (r *UserRepo) GetUnbindStrategy(ctx context.Context, userID uuid.UUID) (string, error) {
	return r.q.GetUnbindStrategy(ctx, userID)
}

func (r *UserRepo) UpdateUnbindStrategy(ctx context.Context, userID uuid.UUID, strategy string) error {
	return r.q.UpdateUnbindStrategy(ctx, sqlcdb.UpdateUnbindStrategyParams{ID: userID, UnbindPendingSmsStrategy: strategy})
}

func (r *UserRepo) GetBalancerStrategy(ctx context.Context, userID uuid.UUID) (string, error) {
	return r.q.GetBalancerStrategy(ctx, userID)
}

func (r *UserRepo) UpdateBalancerStrategy(ctx context.Context, userID uuid.UUID, strategy string) error {
	return r.q.UpdateBalancerStrategy(ctx, sqlcdb.UpdateBalancerStrategyParams{ID: userID, BalancerStrategy: strategy})
}
