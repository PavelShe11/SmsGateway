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

func (r *UserRepo) GetDeviceDefaults(ctx context.Context, userID uuid.UUID) (entity.DeviceDefaults, error) {
	row, err := r.q.GetUserDeviceDefaults(ctx, userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return entity.DeviceDefaults{}, apperr.ErrNotFound
		}
		return entity.DeviceDefaults{}, err
	}
	return entity.DeviceDefaults{
		IsActive:       row.IsActive,
		QueueCapacity:  row.QueueCapacity,
		BalancerWeight: row.BalancerWeight,
	}, nil
}

func (r *UserRepo) UpdateDeviceDefaults(ctx context.Context, userID uuid.UUID, d entity.DeviceDefaults) error {
	return r.q.UpsertUserDeviceDefaults(ctx, sqlcdb.UpsertUserDeviceDefaultsParams{
		UserID:         userID,
		IsActive:       d.IsActive,
		QueueCapacity:  d.QueueCapacity,
		BalancerWeight: d.BalancerWeight,
	})
}

func (r *UserRepo) GetHoldDegradeToReassign(ctx context.Context, userID uuid.UUID) (bool, error) {
	return r.q.GetHoldDegradeToReassign(ctx, userID)
}

func (r *UserRepo) UpdateHoldDegradeToReassign(ctx context.Context, userID uuid.UUID, enabled bool) error {
	return r.q.UpdateHoldDegradeToReassign(ctx, sqlcdb.UpdateHoldDegradeToReassignParams{ID: userID, HoldDegradeToReassign: enabled})
}
