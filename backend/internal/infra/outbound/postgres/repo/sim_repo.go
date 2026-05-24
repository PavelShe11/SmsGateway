package repo

import (
	"context"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

type SimRepo struct {
	q *sqlcdb.Queries
}

func NewSimRepo(db *sqlx.DB) *SimRepo {
	return &SimRepo{q: sqlcdb.New(db)}
}

func mapSim(row sqlcdb.Sim) entity.Sim {
	return entity.Sim{
		ID:       row.ID,
		DeviceID: row.DeviceID,
		Slot:     row.Slot,
		Operator: row.Operator,
	}
}

func (r *SimRepo) Upsert(ctx context.Context, deviceID uuid.UUID, slot int32, operator string) (entity.Sim, error) {
	row, err := r.q.UpsertSim(ctx, sqlcdb.UpsertSimParams{
		DeviceID: deviceID,
		Slot:     slot,
		Operator: operator,
	})
	if err != nil {
		return entity.Sim{}, err
	}
	return mapSim(row), nil
}

func (r *SimRepo) GetByDeviceID(ctx context.Context, deviceID uuid.UUID) ([]entity.Sim, error) {
	rows, err := r.q.GetSimsByDeviceID(ctx, deviceID)
	if err != nil {
		return nil, err
	}
	sims := make([]entity.Sim, 0, len(rows))
	for _, row := range rows {
		sims = append(sims, mapSim(row))
	}
	return sims, nil
}

func (r *SimRepo) GetByID(ctx context.Context, id uuid.UUID) (entity.Sim, error) {
	row, err := r.q.GetSimByID(ctx, id)
	if err != nil {
		return entity.Sim{}, err
	}
	return mapSim(row), nil
}

func (r *SimRepo) GetByDeviceAndSlot(ctx context.Context, deviceID uuid.UUID, slot int32) (entity.Sim, error) {
	row, err := r.q.GetSimByDeviceAndSlot(ctx, sqlcdb.GetSimByDeviceAndSlotParams{
		DeviceID: deviceID,
		Slot:     slot,
	})
	if err != nil {
		return entity.Sim{}, err
	}
	return mapSim(row), nil
}
