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

type SimRepo struct {
	q *sqlcdb.Queries
}

func NewSimRepo(db sqlcdb.DBTX) *SimRepo {
	return &SimRepo{q: sqlcdb.New(db)}
}

func mapSimFields(id uuid.UUID, deviceID uuid.NullUUID, slot sql.NullInt32, operator string, carrierID sql.NullInt32, phoneNumber sql.NullString) entity.Sim {
	return entity.Sim{
		ID:          id,
		DeviceID:    nullUUIDToPtr(deviceID),
		Slot:        nullInt32ToPtr(slot),
		Operator:    operator,
		CarrierID:   nullInt32ToPtr(carrierID),
		PhoneNumber: nullStringToPtr(phoneNumber),
	}
}

// Upsert обновляет/создаёт SIM по heartbeat (запись позиции только — claim/reject-решение
// принимается ДО вызова, в DeviceService.syncSims, см. Task 3).
func (r *SimRepo) Upsert(ctx context.Context, deviceID uuid.UUID, slot int32, operator string, carrierID *int32, phoneNumber *string) (entity.Sim, error) {
	var carID sql.NullInt32
	if carrierID != nil {
		carID = sql.NullInt32{Int32: *carrierID, Valid: true}
	}

	if phoneNumber != nil && *phoneNumber != "" {
		row, err := r.q.UpsertSimByPhoneNumber(ctx, sqlcdb.UpsertSimByPhoneNumberParams{
			DeviceID:    uuid.NullUUID{UUID: deviceID, Valid: true},
			Slot:        sql.NullInt32{Int32: slot, Valid: true},
			Operator:    operator,
			CarrierID:   carID,
			PhoneNumber: sql.NullString{String: *phoneNumber, Valid: true},
		})
		if err != nil {
			return entity.Sim{}, postgres.WrapUnavailable(err)
		}
		return mapSimFields(row.ID, row.DeviceID, row.Slot, row.Operator, row.CarrierID, row.PhoneNumber), nil
	}

	row, err := r.q.UpsertSimByPosition(ctx, sqlcdb.UpsertSimByPositionParams{
		DeviceID:  uuid.NullUUID{UUID: deviceID, Valid: true},
		Slot:      sql.NullInt32{Int32: slot, Valid: true},
		Operator:  operator,
		CarrierID: carID,
	})
	if err != nil {
		return entity.Sim{}, postgres.WrapUnavailable(err)
	}
	return mapSimFields(row.ID, row.DeviceID, row.Slot, row.Operator, row.CarrierID, row.PhoneNumber), nil
}

func (r *SimRepo) GetByDeviceID(ctx context.Context, deviceID uuid.UUID) ([]entity.Sim, error) {
	rows, err := r.q.GetSimsByDeviceID(ctx, uuid.NullUUID{UUID: deviceID, Valid: true})
	if err != nil {
		return nil, postgres.WrapUnavailable(err)
	}
	sims := make([]entity.Sim, 0, len(rows))
	for _, row := range rows {
		sims = append(sims, mapSimFields(row.ID, row.DeviceID, row.Slot, row.Operator, row.CarrierID, row.PhoneNumber))
	}
	return sims, nil
}

func (r *SimRepo) GetByID(ctx context.Context, id uuid.UUID) (entity.Sim, error) {
	row, err := r.q.GetSimByID(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return entity.Sim{}, apperr.ErrNotFound
		}
		return entity.Sim{}, postgres.WrapUnavailable(err)
	}
	return mapSimFields(row.ID, row.DeviceID, row.Slot, row.Operator, row.CarrierID, row.PhoneNumber), nil
}

func (r *SimRepo) GetByDeviceAndSlot(ctx context.Context, deviceID uuid.UUID, slot int32) (entity.Sim, error) {
	row, err := r.q.GetSimByDeviceAndSlot(ctx, sqlcdb.GetSimByDeviceAndSlotParams{
		DeviceID: uuid.NullUUID{UUID: deviceID, Valid: true},
		Slot:     sql.NullInt32{Int32: slot, Valid: true},
	})
	if err != nil {
		return entity.Sim{}, postgres.WrapUnavailable(err)
	}
	return mapSimFields(row.ID, row.DeviceID, row.Slot, row.Operator, row.CarrierID, row.PhoneNumber), nil
}

// GetByPhoneNumber — голый глобальный поиск, без проверки владения. Используется в
// claim/reject-решении heartbeat (Task 3). Для авторизации "принадлежит ли SIM этому
// пользователю" — см. GetByUserIDAndPhoneNumber (Task 5).
func (r *SimRepo) GetByPhoneNumber(ctx context.Context, phoneNumber string) (entity.Sim, error) {
	row, err := r.q.GetSimByPhoneNumber(ctx, sql.NullString{String: phoneNumber, Valid: true})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return entity.Sim{}, apperr.ErrNotFound
		}
		return entity.Sim{}, postgres.WrapUnavailable(err)
	}
	return mapSimFields(row.ID, row.DeviceID, row.Slot, row.Operator, row.CarrierID, row.PhoneNumber), nil
}


func (r *SimRepo) Release(ctx context.Context, id, expectedDeviceID uuid.UUID) (bool, error) {
	n, err := r.q.ReleaseSim(ctx, sqlcdb.ReleaseSimParams{
		ID:       id,
		DeviceID: uuid.NullUUID{UUID: expectedDeviceID, Valid: true},
	})
	if err != nil {
		return false, postgres.WrapUnavailable(err)
	}
	return n == 1, nil
}

func (r *SimRepo) Delete(ctx context.Context, id uuid.UUID) error {
	return postgres.WrapUnavailable(r.q.DeleteSim(ctx, id))
}


// GetByUserIDAndPhoneNumber ищет SIM пользователя по номеру телефона (среди всех его
// устройств) — владение проверяется JOIN'ом через устройство, на котором SIM сейчас
// физически находится, а не отдельным полем (см. Task 1).
func (r *SimRepo) GetByUserIDAndPhoneNumber(ctx context.Context, userID uuid.UUID, phoneNumber string) (entity.Sim, error) {
	row, err := r.q.GetSimByUserIDAndPhoneNumber(ctx, sqlcdb.GetSimByUserIDAndPhoneNumberParams{
		UserID:      uuid.NullUUID{UUID: userID, Valid: true},
		PhoneNumber: sql.NullString{String: phoneNumber, Valid: true},
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return entity.Sim{}, apperr.ErrNotFound
		}
		return entity.Sim{}, postgres.WrapUnavailable(err)
	}
	return mapSimFields(row.ID, row.DeviceID, row.Slot, row.Operator, row.CarrierID, row.PhoneNumber), nil
}
