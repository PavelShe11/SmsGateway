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
		ID:             row.ID,
		UserID:         row.UserID,
		TokenHash:      row.TokenHash,
		Name:           row.Name,
		ShortID:        row.ShortID,
		IsActive:       row.IsActive,
		ToSim:          row.ToSim,
		SmsDelay:       row.SmsDelay,
		Battery:        row.Battery,
		IsCharging:     row.IsCharging,
		IsOnline:       row.IsOnline,
		SimList:        entity.ParseSimList(row.SimList),
		CreatedAt:      row.CreatedAt,
		AgentVersion:   nullStringToPtr(row.AgentVersion),
		AndroidVersion: nullStringToPtr(row.AndroidVersion),
		AndroidID:      nullStringToPtr(row.AndroidID),
	}
	if row.LastOnlineAt.Valid {
		d.LastOnlineAt = &row.LastOnlineAt.Time
	}
	return d
}

func mapDeviceListRow(row sqlcdb.FindAllDevicesByUserIDRow) *entity.Device {
	d := &entity.Device{
		ID:             row.ID,
		UserID:         row.UserID,
		TokenHash:      row.TokenHash,
		Name:           row.Name,
		ShortID:        row.ShortID,
		IsActive:       row.IsActive,
		ToSim:          row.ToSim,
		SmsDelay:       row.SmsDelay,
		Battery:        row.Battery,
		IsCharging:     row.IsCharging,
		IsOnline:       row.IsOnline,
		Queue:          row.Queue,
		SimList:        entity.ParseSimList(row.SimList),
		CreatedAt:      row.CreatedAt,
		AgentVersion:   nullStringToPtr(row.AgentVersion),
		AndroidVersion: nullStringToPtr(row.AndroidVersion),
		AndroidID:      nullStringToPtr(row.AndroidID),
	}
	if row.LastOnlineAt.Valid {
		d.LastOnlineAt = &row.LastOnlineAt.Time
	}
	return d
}

func mapDeviceByIDRow(row sqlcdb.FindDeviceByIDRow) *entity.Device {
	d := &entity.Device{
		ID:             row.ID,
		UserID:         row.UserID,
		TokenHash:      row.TokenHash,
		Name:           row.Name,
		ShortID:        row.ShortID,
		IsActive:       row.IsActive,
		ToSim:          row.ToSim,
		SmsDelay:       row.SmsDelay,
		Battery:        row.Battery,
		IsCharging:     row.IsCharging,
		IsOnline:       row.IsOnline,
		Queue:          row.Queue,
		SimList:        entity.ParseSimList(row.SimList),
		CreatedAt:      row.CreatedAt,
		AgentVersion:   nullStringToPtr(row.AgentVersion),
		AndroidVersion: nullStringToPtr(row.AndroidVersion),
		AndroidID:      nullStringToPtr(row.AndroidID),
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
		devices = append(devices, mapDeviceListRow(row))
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
	return mapDeviceByIDRow(row), nil
}

func (r *DeviceRepo) UpdateSettings(ctx context.Context, id, userID uuid.UUID, isActive *bool, toSim *int32, smsDelay *int32, name *string) error {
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
	if name != nil {
		params.Name = sql.NullString{String: *name, Valid: true}
	}
	return r.q.UpdateDeviceSettings(ctx, params)
}

func (r *DeviceRepo) Delete(ctx context.Context, id, userID uuid.UUID) error {
	return r.q.DeleteDevice(ctx, sqlcdb.DeleteDeviceParams{
		ID:     id,
		UserID: userID,
	})
}

func (r *DeviceRepo) Create(ctx context.Context, userID uuid.UUID, name, tokenHash, shortID, androidID string) (*entity.Device, error) {
	row, err := r.q.CreateDevice(ctx, sqlcdb.CreateDeviceParams{
		UserID:    userID,
		TokenHash: tokenHash,
		Name:      name,
		ShortID:   shortID,
		AndroidID: sql.NullString{String: androidID, Valid: androidID != ""},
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

func (r *DeviceRepo) UpdateHeartbeat(ctx context.Context, id uuid.UUID, battery int32, isCharging bool, simList []entity.SimInfo, agentVersion, androidVersion *string) error {
	simListJSON, err := json.Marshal(simList)
	if err != nil {
		return err
	}
	return r.q.UpdateDeviceHeartbeat(ctx, sqlcdb.UpdateDeviceHeartbeatParams{
		ID:             id,
		Battery:        battery,
		IsCharging:     isCharging,
		SimList:        simListJSON,
		AgentVersion:   sql.NullString{String: ptrStr(agentVersion), Valid: agentVersion != nil},
		AndroidVersion: sql.NullString{String: ptrStr(androidVersion), Valid: androidVersion != nil},
	})
}

func ptrStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}


func (r *DeviceRepo) SetOnline(ctx context.Context, id uuid.UUID, isOnline bool) error {
	return r.q.SetDeviceOnline(ctx, sqlcdb.SetDeviceOnlineParams{
		ID:       id,
		IsOnline: isOnline,
	})
}

func mapDeviceByUserIDAndAndroidIDRow(row sqlcdb.FindDeviceByUserIDAndAndroidIDRow) *entity.Device {
	d := &entity.Device{
		ID:             row.ID,
		UserID:         row.UserID,
		TokenHash:      row.TokenHash,
		Name:           row.Name,
		ShortID:        row.ShortID,
		IsActive:       row.IsActive,
		ToSim:          row.ToSim,
		SmsDelay:       row.SmsDelay,
		Battery:        row.Battery,
		IsCharging:     row.IsCharging,
		IsOnline:       row.IsOnline,
		Queue:          row.Queue,
		SimList:        entity.ParseSimList(row.SimList),
		CreatedAt:      row.CreatedAt,
		AgentVersion:   nullStringToPtr(row.AgentVersion),
		AndroidVersion: nullStringToPtr(row.AndroidVersion),
		AndroidID:      nullStringToPtr(row.AndroidID),
	}
	if row.LastOnlineAt.Valid {
		d.LastOnlineAt = &row.LastOnlineAt.Time
	}
	return d
}

func (r *DeviceRepo) FindByUserIDAndAndroidID(ctx context.Context, userID uuid.UUID, androidID string) (*entity.Device, error) {
	row, err := r.q.FindDeviceByUserIDAndAndroidID(ctx, sqlcdb.FindDeviceByUserIDAndAndroidIDParams{
		UserID:    userID,
		AndroidID: sql.NullString{String: androidID, Valid: true},
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperr.ErrNotFound
		}
		return nil, err
	}
	return mapDeviceByUserIDAndAndroidIDRow(row), nil
}

func (r *DeviceRepo) Rebind(ctx context.Context, id uuid.UUID, tokenHash string) (*entity.Device, error) {
	row, err := r.q.RebindDevice(ctx, sqlcdb.RebindDeviceParams{
		ID:        id,
		TokenHash: tokenHash,
	})
	if err != nil {
		return nil, err
	}
	return mapDevice(row), nil
}

// FindUserIDByDeviceID возвращает владельца устройства. Используется во внутренних,
// уже аутентифицированных по device_token путях (например heartbeat), где userID ещё не известен.
func (r *DeviceRepo) FindUserIDByDeviceID(ctx context.Context, deviceID uuid.UUID) (uuid.UUID, error) {
	userID, err := r.q.GetDeviceUserID(ctx, deviceID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return uuid.Nil, apperr.ErrNotFound
		}
		return uuid.Nil, err
	}
	return userID, nil
}

func (r *DeviceRepo) GetStatsSummary(ctx context.Context, userID uuid.UUID) (entity.DeviceStatsSummary, error) {
	row, err := r.q.GetDeviceStatsSummary(ctx, userID)
	if err != nil {
		return entity.DeviceStatsSummary{}, err
	}
	return entity.DeviceStatsSummary{
		Total:      row.Total,
		Online:     row.Online,
		TotalQueue: row.TotalQueue,
	}, nil
}

func (r *DeviceRepo) GetMinBatteryDevice(ctx context.Context, userID uuid.UUID) (*entity.MinBatteryDevice, error) {
	row, err := r.q.GetMinBatteryDevice(ctx, userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &entity.MinBatteryDevice{
		ID:      row.ID,
		Name:    row.Name,
		Battery: int32(row.Battery),
	}, nil
}
