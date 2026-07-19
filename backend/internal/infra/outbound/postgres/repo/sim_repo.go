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

type SimRepo struct {
	q *sqlcdb.Queries
}

func NewSimRepo(db *sqlx.DB) *SimRepo {
	return &SimRepo{q: sqlcdb.New(db)}
}

func nullInt64ToPtr(n sql.NullInt64) *int64 {
	if n.Valid {
		v := n.Int64
		return &v
	}
	return nil
}

func mapSimFields(id, userID uuid.UUID, deviceID uuid.NullUUID, slot sql.NullInt32, operator string, subscriptionID sql.NullInt64, carrierID sql.NullInt32, phoneNumber sql.NullString) entity.Sim {
	return entity.Sim{
		ID:             id,
		UserID:         userID,
		DeviceID:       nullUUIDToPtr(deviceID),
		Slot:           nullInt32ToPtr(slot),
		Operator:       operator,
		SubscriptionID: nullInt64ToPtr(subscriptionID),
		CarrierID:      nullInt32ToPtr(carrierID),
		PhoneNumber:    nullStringToPtr(phoneNumber),
	}
}

// Upsert обновляет/создаёт SIM по heartbeat. С известным номером телефона SIM —
// самостоятельная сущность (identity = user_id+phone_number), которая просто
// переезжает на новую позицию (device_id, slot) при переезде между устройствами.
// Без номера (не удалось прочитать) — работаем по позиции, как раньше.
func (r *SimRepo) Upsert(ctx context.Context, userID, deviceID uuid.UUID, slot int32, operator string, subscriptionID *int64, carrierID *int32, phoneNumber *string) (entity.Sim, error) {
	var subID sql.NullInt64
	if subscriptionID != nil {
		subID = sql.NullInt64{Int64: *subscriptionID, Valid: true}
	}
	var carID sql.NullInt32
	if carrierID != nil {
		carID = sql.NullInt32{Int32: *carrierID, Valid: true}
	}

	if phoneNumber != nil && *phoneNumber != "" {
		row, err := r.q.UpsertSimByPhoneNumber(ctx, sqlcdb.UpsertSimByPhoneNumberParams{
			UserID:         userID,
			DeviceID:       uuid.NullUUID{UUID: deviceID, Valid: true},
			Slot:           sql.NullInt32{Int32: slot, Valid: true},
			Operator:       operator,
			SubscriptionID: subID,
			CarrierID:      carID,
			PhoneNumber:    sql.NullString{String: *phoneNumber, Valid: true},
		})
		if err != nil {
			return entity.Sim{}, err
		}
		return mapSimFields(row.ID, row.UserID, row.DeviceID, row.Slot, row.Operator, row.SubscriptionID, row.CarrierID, row.PhoneNumber), nil
	}

	row, err := r.q.UpsertSimByPosition(ctx, sqlcdb.UpsertSimByPositionParams{
		UserID:         userID,
		DeviceID:       uuid.NullUUID{UUID: deviceID, Valid: true},
		Slot:           sql.NullInt32{Int32: slot, Valid: true},
		Operator:       operator,
		SubscriptionID: subID,
		CarrierID:      carID,
	})
	if err != nil {
		return entity.Sim{}, err
	}
	return mapSimFields(row.ID, row.UserID, row.DeviceID, row.Slot, row.Operator, row.SubscriptionID, row.CarrierID, row.PhoneNumber), nil
}

func (r *SimRepo) GetByDeviceID(ctx context.Context, deviceID uuid.UUID) ([]entity.Sim, error) {
	rows, err := r.q.GetSimsByDeviceID(ctx, uuid.NullUUID{UUID: deviceID, Valid: true})
	if err != nil {
		return nil, err
	}
	sims := make([]entity.Sim, 0, len(rows))
	for _, row := range rows {
		sims = append(sims, mapSimFields(row.ID, row.UserID, row.DeviceID, row.Slot, row.Operator, row.SubscriptionID, row.CarrierID, row.PhoneNumber))
	}
	return sims, nil
}

func (r *SimRepo) GetByID(ctx context.Context, id uuid.UUID) (entity.Sim, error) {
	row, err := r.q.GetSimByID(ctx, id)
	if err != nil {
		return entity.Sim{}, err
	}
	return mapSimFields(row.ID, row.UserID, row.DeviceID, row.Slot, row.Operator, row.SubscriptionID, row.CarrierID, row.PhoneNumber), nil
}

func (r *SimRepo) GetByDeviceAndSlot(ctx context.Context, deviceID uuid.UUID, slot int32) (entity.Sim, error) {
	row, err := r.q.GetSimByDeviceAndSlot(ctx, sqlcdb.GetSimByDeviceAndSlotParams{
		DeviceID: uuid.NullUUID{UUID: deviceID, Valid: true},
		Slot:     sql.NullInt32{Int32: slot, Valid: true},
	})
	if err != nil {
		return entity.Sim{}, err
	}
	return mapSimFields(row.ID, row.UserID, row.DeviceID, row.Slot, row.Operator, row.SubscriptionID, row.CarrierID, row.PhoneNumber), nil
}

// GetByUserIDAndPhoneNumber ищет SIM пользователя по номеру телефона (среди всех его устройств).
func (r *SimRepo) GetByUserIDAndPhoneNumber(ctx context.Context, userID uuid.UUID, phoneNumber string) (entity.Sim, error) {
	row, err := r.q.GetSimByUserIDAndPhoneNumber(ctx, sqlcdb.GetSimByUserIDAndPhoneNumberParams{
		UserID:      userID,
		PhoneNumber: sql.NullString{String: phoneNumber, Valid: true},
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return entity.Sim{}, apperr.ErrNotFound
		}
		return entity.Sim{}, err
	}
	return mapSimFields(row.ID, row.UserID, row.DeviceID, row.Slot, row.Operator, row.SubscriptionID, row.CarrierID, row.PhoneNumber), nil
}
