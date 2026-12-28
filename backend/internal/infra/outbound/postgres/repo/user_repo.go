package repo

import (
	"context"
	"database/sql"
	"errors"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/google/uuid"
)

type UserRepo struct {
	q *sqlcdb.Queries
}

func NewUserRepo(db sqlcdb.DBTX) *UserRepo {
	return &UserRepo{q: sqlcdb.New(db)}
}

func (r *UserRepo) FindByEmail(ctx context.Context, email string) (*entity.User, error) {
	row, err := r.q.FindUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperr.ErrNotFound
		}
		return nil, postgres.WrapUnavailable(err)
	}
	return &entity.User{ID: row.ID, Email: row.Email, CreatedAt: row.CreatedAt}, nil
}

func (r *UserRepo) Create(ctx context.Context, email string) (*entity.User, error) {
	row, err := r.q.CreateUser(ctx, email)
	if err != nil {
		return nil, postgres.WrapUnavailable(err)
	}
	return &entity.User{ID: row.ID, Email: row.Email, CreatedAt: row.CreatedAt}, nil
}

func (r *UserRepo) GetUnbindStrategy(ctx context.Context, userID uuid.UUID) (string, error) {
	v, err := r.q.GetUnbindStrategy(ctx, userID)
	return v, postgres.WrapUnavailable(err)
}

func (r *UserRepo) UpdateUnbindStrategy(ctx context.Context, userID uuid.UUID, strategy string) error {
	return postgres.WrapUnavailable(r.q.UpdateUnbindStrategy(ctx, sqlcdb.UpdateUnbindStrategyParams{ID: userID, UnbindPendingSmsStrategy: strategy}))
}

func (r *UserRepo) GetBalancerStrategy(ctx context.Context, userID uuid.UUID) (string, error) {
	v, err := r.q.GetBalancerStrategy(ctx, userID)
	return v, postgres.WrapUnavailable(err)
}

func (r *UserRepo) UpdateBalancerStrategy(ctx context.Context, userID uuid.UUID, strategy string) error {
	return postgres.WrapUnavailable(r.q.UpdateBalancerStrategy(ctx, sqlcdb.UpdateBalancerStrategyParams{ID: userID, BalancerStrategy: strategy}))
}

func (r *UserRepo) GetDeviceDefaults(ctx context.Context, userID uuid.UUID) (entity.DeviceDefaults, error) {
	row, err := r.q.GetUserDeviceDefaults(ctx, userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return entity.DeviceDefaults{}, apperr.ErrNotFound
		}
		return entity.DeviceDefaults{}, postgres.WrapUnavailable(err)
	}
	return entity.DeviceDefaults{
		IsActive:       row.IsActive,
		QueueCapacity:  row.QueueCapacity,
		BalancerWeight: row.BalancerWeight,
	}, nil
}

func (r *UserRepo) UpdateDeviceDefaults(ctx context.Context, userID uuid.UUID, d entity.DeviceDefaults) error {
	n, err := r.q.UpdateUserDeviceDefaults(ctx, sqlcdb.UpdateUserDeviceDefaultsParams{
		ID:                          userID,
		DeviceDefaultIsActive:       d.IsActive,
		DeviceDefaultQueueCapacity:  d.QueueCapacity,
		DeviceDefaultBalancerWeight: d.BalancerWeight,
	})
	if err != nil {
		return postgres.WrapUnavailable(err)
	}
	if n == 0 {
		return apperr.ErrNotFound
	}
	return nil
}

func (r *UserRepo) GetHoldDegradeToReassign(ctx context.Context, userID uuid.UUID) (bool, error) {
	v, err := r.q.GetHoldDegradeToReassign(ctx, userID)
	return v, postgres.WrapUnavailable(err)
}

func (r *UserRepo) UpdateHoldDegradeToReassign(ctx context.Context, userID uuid.UUID, enabled bool) error {
	return postgres.WrapUnavailable(r.q.UpdateHoldDegradeToReassign(ctx, sqlcdb.UpdateHoldDegradeToReassignParams{ID: userID, HoldDegradeToReassign: enabled}))
}
