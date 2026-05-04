package repo

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

type DeviceRepo struct {
	q *sqlcdb.Queries
}

func NewDeviceRepo(db *sqlx.DB) *DeviceRepo {
	return &DeviceRepo{q: sqlcdb.New(db)}
}

func mapDevice(row sqlcdb.Device) *entity.Device {
	d := &entity.Device{
		ID:         row.ID,
		UserID:     row.UserID,
		TokenHash:  row.TokenHash,
		Name:       row.Name,
		IsActive:   row.IsActive,
		ToSim:      row.ToSim,
		SmsDelay:   row.SmsDelay,
		Battery:    row.Battery,
		IsCharging: row.IsCharging,
		IsOnline:   row.IsOnline,
		SimList:    entity.ParseSimList(row.SimList),
		CreatedAt:  row.CreatedAt,
	}
	if row.LastOnlineAt.Valid {
		d.LastOnlineAt = &row.LastOnlineAt.Time
	}
	return d
}

func (r *DeviceRepo) FindAllByUserID(ctx context.Context, userID uuid.UUID) ([]*entity.Device, error) {
	rows, err := r.q.FindAllDevicesByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	devices := make([]*entity.Device, 0, len(rows))
	for _, row := range rows {
		devices = append(devices, mapDevice(row))
	}
	return devices, nil
}

func (r *DeviceRepo) FindByID(ctx context.Context, id, userID uuid.UUID) (*entity.Device, error) {
	row, err := r.q.FindDeviceByID(ctx, sqlcdb.FindDeviceByIDParams{
		ID:     id,
		UserID: userID,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperr.ErrNotFound
		}
		return nil, err
	}
	return mapDevice(row), nil
}

func (r *DeviceRepo) UpdateSettings(ctx context.Context, id, userID uuid.UUID, isActive *bool, toSim *int32, smsDelay *int32) error {
	params := sqlcdb.UpdateDeviceSettingsParams{
		ID:     id,
		UserID: userID,
	}
	if isActive != nil {
		params.IsActive = sql.NullBool{Bool: *isActive, Valid: true}
	}
	if toSim != nil {
		params.ToSim = sql.NullInt32{Int32: *toSim, Valid: true}
	}
	if smsDelay != nil {
		params.SmsDelay = sql.NullInt32{Int32: *smsDelay, Valid: true}
	}
	return r.q.UpdateDeviceSettings(ctx, params)
}

func (r *DeviceRepo) Delete(ctx context.Context, id, userID uuid.UUID) error {
	return r.q.DeleteDevice(ctx, sqlcdb.DeleteDeviceParams{
		ID:     id,
		UserID: userID,
	})
}

func (r *DeviceRepo) Create(ctx context.Context, userID uuid.UUID, name, tokenHash string) (*entity.Device, error) {
	row, err := r.q.CreateDevice(ctx, sqlcdb.CreateDeviceParams{
		UserID:    userID,
		TokenHash: tokenHash,
		Name:      name,
	})
	if err != nil {
		return nil, err
	}
	return mapDevice(row), nil
}

func (r *DeviceRepo) FindByTokenHash(ctx context.Context, tokenHash string) (*entity.Device, error) {
	row, err := r.q.FindDeviceByTokenHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperr.ErrNotFound
		}
		return nil, err
	}
	return mapDevice(row), nil
}

func (r *DeviceRepo) UpdateHeartbeat(ctx context.Context, id uuid.UUID, battery int32, isCharging bool, simList []entity.SimInfo) error {
	simListJSON, err := json.Marshal(simList)
	if err != nil {
		return err
	}
	return r.q.UpdateDeviceHeartbeat(ctx, sqlcdb.UpdateDeviceHeartbeatParams{
		ID:         id,
		Battery:    battery,
		IsCharging: isCharging,
		SimList:    simListJSON,
	})
}

func (r *DeviceRepo) SetOnline(ctx context.Context, id uuid.UUID, isOnline bool) error {
	return r.q.SetDeviceOnline(ctx, sqlcdb.SetDeviceOnlineParams{
		ID:       id,
		IsOnline: isOnline,
	})
}
