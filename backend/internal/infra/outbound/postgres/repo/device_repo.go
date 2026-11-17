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

type DeviceRepo struct {
	q *sqlcdb.Queries
}

func NewDeviceRepo(db sqlcdb.DBTX) *DeviceRepo {
	return &DeviceRepo{q: sqlcdb.New(db)}
}

// mapDevice маппит голую строку devices (без настроек) — единственный её источник
// теперь CreateDevice. Поля настроек у результата нулевые; вызывающий дочитывает
// устройство целиком после провижининга.
func mapDevice(row sqlcdb.Device) *entity.Device {
	d := &entity.Device{
		ID:               row.ID,
		Status:           entity.DeviceStatus(row.Status),
		OnlineConnID:     nullUUIDToPtr(row.OnlineConnID),
		UserID:           nullUUIDToPtr(row.UserID),
		ShortID:          row.ShortID,
		Battery:          row.Battery,
		IsCharging:       row.IsCharging,
		IsOnline:         row.IsOnline,
		CreatedAt:        row.CreatedAt,
		AgentVersion:     nullStringToPtr(row.AgentVersion),
		AndroidVersion:   nullStringToPtr(row.AndroidVersion),
		AndroidID:        nullStringToPtr(row.AndroidID),
		OnlineInstanceID: nullStringToPtr(row.OnlineInstanceID),
	}
	if row.LastOnlineAt.Valid {
		d.LastOnlineAt = &row.LastOnlineAt.Time
	}
	return d
}

func mapDeviceByIDRawRow(row sqlcdb.FindDeviceByIDRawRow) *entity.Device {
	d := &entity.Device{
		ID:               row.ID,
		Status:           entity.DeviceStatus(row.Status),
		OnlineConnID:     nullUUIDToPtr(row.OnlineConnID),
		UserID:           nullUUIDToPtr(row.UserID),
		Name:             row.Name,
		ShortID:          row.ShortID,
		IsActive:         row.IsActive,
		DefaultSimID:     nullUUIDToPtr(row.DefaultSimID),
		Battery:          row.Battery,
		IsCharging:       row.IsCharging,
		IsOnline:         row.IsOnline,
		QueueCapacity:    row.QueueCapacity,
		BalancerWeight:   row.BalancerWeight,
		CreatedAt:        row.CreatedAt,
		AgentVersion:     nullStringToPtr(row.AgentVersion),
		AndroidVersion:   nullStringToPtr(row.AndroidVersion),
		AndroidID:        nullStringToPtr(row.AndroidID),
		OnlineInstanceID: nullStringToPtr(row.OnlineInstanceID),
	}
	if row.LastOnlineAt.Valid {
		d.LastOnlineAt = &row.LastOnlineAt.Time
	}
	return d
}

func mapDeviceListRow(row sqlcdb.FindAllDevicesByUserIDRow) *entity.Device {
	d := &entity.Device{
		ID:               row.ID,
		Status:           entity.DeviceStatus(row.Status),
		OnlineConnID:     nullUUIDToPtr(row.OnlineConnID),
		UserID:           nullUUIDToPtr(row.UserID),
		Name:             row.Name,
		ShortID:          row.ShortID,
		IsActive:         row.IsActive,
		DefaultSimID:     nullUUIDToPtr(row.DefaultSimID),
		Battery:          row.Battery,
		IsCharging:       row.IsCharging,
		IsOnline:         row.IsOnline,
		QueueCapacity:    row.QueueCapacity,
		BalancerWeight:   row.BalancerWeight,
		Queue:            row.Queue,
		Backlog:          row.Backlog,
		CreatedAt:        row.CreatedAt,
		AgentVersion:     nullStringToPtr(row.AgentVersion),
		AndroidVersion:   nullStringToPtr(row.AndroidVersion),
		AndroidID:        nullStringToPtr(row.AndroidID),
		OnlineInstanceID: nullStringToPtr(row.OnlineInstanceID),
	}
	if row.LastOnlineAt.Valid {
		d.LastOnlineAt = &row.LastOnlineAt.Time
	}
	return d
}

func mapDeviceByIDRow(row sqlcdb.FindDeviceByIDRow) *entity.Device {
	d := &entity.Device{
		ID:               row.ID,
		Status:           entity.DeviceStatus(row.Status),
		OnlineConnID:     nullUUIDToPtr(row.OnlineConnID),
		UserID:           nullUUIDToPtr(row.UserID),
		Name:             row.Name,
		ShortID:          row.ShortID,
		IsActive:         row.IsActive,
		DefaultSimID:     nullUUIDToPtr(row.DefaultSimID),
		Battery:          row.Battery,
		IsCharging:       row.IsCharging,
		IsOnline:         row.IsOnline,
		QueueCapacity:    row.QueueCapacity,
		BalancerWeight:   row.BalancerWeight,
		Queue:            row.Queue,
		Backlog:          row.Backlog,
		CreatedAt:        row.CreatedAt,
		AgentVersion:     nullStringToPtr(row.AgentVersion),
		AndroidVersion:   nullStringToPtr(row.AndroidVersion),
		AndroidID:        nullStringToPtr(row.AndroidID),
		OnlineInstanceID: nullStringToPtr(row.OnlineInstanceID),
	}
	if row.LastOnlineAt.Valid {
		d.LastOnlineAt = &row.LastOnlineAt.Time
	}
	return d
}

func simInfoFromRow(row sqlcdb.Sim) entity.SimInfo {
	var slot int
	if row.Slot.Valid {
		slot = int(row.Slot.Int32)
	}
	return entity.SimInfo{
		ID:          row.ID.String(),
		Slot:        slot,
		Operator:    row.Operator,
		CarrierID:   nullInt32ToPtr(row.CarrierID),
		PhoneNumber: nullStringToPtr(row.PhoneNumber),
	}
}

// simListByDeviceIDs грузит SIM для набора устройств одним батч-запросом (вместо N+1)
// и группирует их по device_id. Заменяет прежний jsonb_agg/jsonb_build_object в SQL —
// sqlc не может типизировать вычисляемый jsonb-подзапрос, поэтому колонка приходила как
// any/[]byte и требовала ручного json.Unmarshal в Go без проверки типов на компиляции.
func (r *DeviceRepo) simListByDeviceIDs(ctx context.Context, deviceIDs []uuid.UUID) (map[uuid.UUID][]entity.SimInfo, error) {
	if len(deviceIDs) == 0 {
		return nil, nil
	}
	rows, err := r.q.GetSimsByDeviceIDs(ctx, deviceIDs)
	if err != nil {
		return nil, postgres.WrapUnavailable(err)
	}
	result := make(map[uuid.UUID][]entity.SimInfo, len(deviceIDs))
	for _, row := range rows {
		if !row.DeviceID.Valid {
			continue
		}
		result[row.DeviceID.UUID] = append(result[row.DeviceID.UUID], simInfoFromRow(row))
	}
	return result, nil
}

func mapDeviceByAndroidIDRow(row sqlcdb.FindDeviceByAndroidIDRow) *entity.Device {
	d := &entity.Device{
		ID:               row.ID,
		Status:           entity.DeviceStatus(row.Status),
		OnlineConnID:     nullUUIDToPtr(row.OnlineConnID),
		UserID:           nullUUIDToPtr(row.UserID),
		Name:             row.Name,
		ShortID:          row.ShortID,
		IsActive:         row.IsActive,
		DefaultSimID:     nullUUIDToPtr(row.DefaultSimID),
		Battery:          row.Battery,
		IsCharging:       row.IsCharging,
		IsOnline:         row.IsOnline,
		QueueCapacity:    row.QueueCapacity,
		BalancerWeight:   row.BalancerWeight,
		Queue:            row.Queue,
		Backlog:          row.Backlog,
		CreatedAt:        row.CreatedAt,
		AgentVersion:     nullStringToPtr(row.AgentVersion),
		AndroidVersion:   nullStringToPtr(row.AndroidVersion),
		AndroidID:        nullStringToPtr(row.AndroidID),
		OnlineInstanceID: nullStringToPtr(row.OnlineInstanceID),
	}
	if row.LastOnlineAt.Valid {
		d.LastOnlineAt = &row.LastOnlineAt.Time
	}
	return d
}

// FindAllByUserID — два отдельных typed-запроса вместо одного с jsonb_agg на sim_list:
// сперва устройства, затем единым батч-запросом SIM всех этих устройств (см.
// simListByDeviceIDs), группировка — в Go. Сигнатура метода не меняется, меняется
// только то, как собирается результат.
func (r *DeviceRepo) FindAllByUserID(ctx context.Context, userID uuid.UUID) ([]*entity.Device, error) {
	rows, err := r.q.FindAllDevicesByUserID(ctx, uuid.NullUUID{UUID: userID, Valid: true})
	if err != nil {
		return nil, postgres.WrapUnavailable(err)
	}
	return r.withSims(ctx, rows)
}

// FindPage — страница таблицы «Устройства» (ListDevicesPage).
func (r *DeviceRepo) FindPage(ctx context.Context, userID uuid.UUID, status, search string, limit, offset int32) ([]*entity.Device, error) {
	rows, err := r.q.ListDevicesPage(ctx, sqlcdb.ListDevicesPageParams{
		UserID:     uuid.NullUUID{UUID: userID, Valid: true},
		Status:     status,
		Search:     search,
		PageSize:   limit,
		PageOffset: offset,
	})
	if err != nil {
		return nil, postgres.WrapUnavailable(err)
	}
	list := make([]sqlcdb.FindAllDevicesByUserIDRow, len(rows))
	for i, row := range rows {
		list[i] = sqlcdb.FindAllDevicesByUserIDRow(row)
	}
	return r.withSims(ctx, list)
}

// CountByStatus — счётчики вкладок таблицы «Устройства» с тем же поиском, что у FindPage.
func (r *DeviceRepo) CountByStatus(ctx context.Context, userID uuid.UUID, search string) (entity.DeviceCounts, error) {
	row, err := r.q.CountDevicesByStatus(ctx, sqlcdb.CountDevicesByStatusParams{
		UserID: uuid.NullUUID{UUID: userID, Valid: true},
		Search: search,
	})
	if err != nil {
		return entity.DeviceCounts{}, postgres.WrapUnavailable(err)
	}
	return entity.DeviceCounts{All: row.AllCount, Online: row.Online, Offline: row.Offline, Active: row.Active, Inactive: row.Inactive}, nil
}

// FindForDashboard — первые limit телефонов в порядке дашборда (ListDashboardDevices).
func (r *DeviceRepo) FindForDashboard(ctx context.Context, userID uuid.UUID, limit int32) ([]*entity.Device, error) {
	rows, err := r.q.ListDashboardDevices(ctx, sqlcdb.ListDashboardDevicesParams{
		UserID:   uuid.NullUUID{UUID: userID, Valid: true},
		PageSize: limit,
	})
	if err != nil {
		return nil, postgres.WrapUnavailable(err)
	}
	list := make([]sqlcdb.FindAllDevicesByUserIDRow, len(rows))
	for i, row := range rows {
		list[i] = sqlcdb.FindAllDevicesByUserIDRow(row)
	}
	return r.withSims(ctx, list)
}

// withSims маппит строки списка устройств и добирает SIM всех этих устройств одним
// батч-запросом (см. simListByDeviceIDs).
func (r *DeviceRepo) withSims(ctx context.Context, rows []sqlcdb.FindAllDevicesByUserIDRow) ([]*entity.Device, error) {
	deviceIDs := make([]uuid.UUID, len(rows))
	for i, row := range rows {
		deviceIDs[i] = row.ID
	}
	simsByDevice, err := r.simListByDeviceIDs(ctx, deviceIDs)
	if err != nil {
		return nil, postgres.WrapUnavailable(err)
	}

	devices := make([]*entity.Device, 0, len(rows))
	for _, row := range rows {
		d := mapDeviceListRow(row)
		d.SimList = simsByDevice[row.ID]
		devices = append(devices, d)
	}
	return devices, nil
}

func (r *DeviceRepo) FindByID(ctx context.Context, id, userID uuid.UUID) (*entity.Device, error) {
	row, err := r.q.FindDeviceByID(ctx, sqlcdb.FindDeviceByIDParams{
		ID:     id,
		UserID: uuid.NullUUID{UUID: userID, Valid: true},
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperr.ErrNotFound
		}
		return nil, postgres.WrapUnavailable(err)
	}

	d := mapDeviceByIDRow(row)
	simsByDevice, err := r.simListByDeviceIDs(ctx, []uuid.UUID{id})
	if err != nil {
		return nil, postgres.WrapUnavailable(err)
	}
	d.SimList = simsByDevice[id]
	return d, nil
}

// FindByIDRaw возвращает устройство без фильтра по владельцу — нужен для auth-путей,
// где текущий владелец сессии ещё неизвестен на момент лукапа (устройство может быть
// отвязано, т.е. devices.user_id = NULL).
func (r *DeviceRepo) FindByIDRaw(ctx context.Context, id uuid.UUID) (*entity.Device, error) {
	row, err := r.q.FindDeviceByIDRaw(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperr.ErrNotFound
		}
		return nil, postgres.WrapUnavailable(err)
	}
	return mapDeviceByIDRawRow(row), nil
}

// UpdateSettings — clearDefaultSim=true сбрасывает default_sim_id в NULL ("авто"),
// defaultSimID!=nil выставляет конкретную SIM; оба варианта взаимоисключающие
// (см. EditDevice, разбирающий строку запроса в эту пару).
func (r *DeviceRepo) UpdateSettings(ctx context.Context, id, userID uuid.UUID, isActive *bool, clearDefaultSim bool, defaultSimID *uuid.UUID, name *string, queueCapacity *int32, balancerWeight *int32) error {
	params := sqlcdb.UpdateDeviceSettingsParams{
		DeviceID:        id,
		UserID:          userID,
		ClearDefaultSim: clearDefaultSim,
	}
	if isActive != nil {
		params.IsActive = sql.NullBool{Bool: *isActive, Valid: true}
	}
	if defaultSimID != nil {
		params.DefaultSimID = uuid.NullUUID{UUID: *defaultSimID, Valid: true}
	}
	if name != nil {
		params.Name = sql.NullString{String: *name, Valid: true}
	}
	if queueCapacity != nil {
		params.QueueCapacity = sql.NullInt32{Int32: *queueCapacity, Valid: true}
	}
	if balancerWeight != nil {
		params.BalancerWeight = sql.NullInt32{Int32: *balancerWeight, Valid: true}
	}
	return postgres.WrapUnavailable(r.q.UpdateDeviceSettings(ctx, params))
}

func (r *DeviceRepo) Delete(ctx context.Context, id, userID uuid.UUID) error {
	return postgres.WrapUnavailable(r.q.DeleteDevice(ctx, sqlcdb.DeleteDeviceParams{
		ID:     id,
		UserID: uuid.NullUUID{UUID: userID, Valid: true},
	}))
}

func (r *DeviceRepo) Create(ctx context.Context, userID uuid.UUID, shortID, androidID string) (*entity.Device, error) {
	row, err := r.q.CreateDevice(ctx, sqlcdb.CreateDeviceParams{
		UserID:    uuid.NullUUID{UUID: userID, Valid: true},
		ShortID:   shortID,
		AndroidID: sql.NullString{String: androidID, Valid: androidID != ""},
	})
	if err != nil {
		return nil, postgres.WrapUnavailable(err)
	}
	return mapDevice(row), nil
}

// ProvisionSettings заводит настройки пары (устройство, пользователь), если их ещё нет.
// Существующую строку не трогает — на этом и держится восстановление настроек при
// повторной привязке к тому же аккаунту.
func (r *DeviceRepo) ProvisionSettings(ctx context.Context, deviceID, userID uuid.UUID, name string) error {
	return postgres.WrapUnavailable(r.q.ProvisionDeviceSettings(ctx, sqlcdb.ProvisionDeviceSettingsParams{
		DeviceID: deviceID,
		UserID:   userID,
		Name:     name,
	}))
}

// UpdateHeartbeat возвращает is_online устройства на момент записи: heartbeat онлайн не
// меняет, а сервис по этому значению замечает рассинхрон с живым сокетом.
func (r *DeviceRepo) UpdateHeartbeat(ctx context.Context, id uuid.UUID, battery int32, isCharging bool, agentVersion, androidVersion *string) (bool, error) {
	online, err := r.q.UpdateDeviceHeartbeat(ctx, sqlcdb.UpdateDeviceHeartbeatParams{
		ID:             id,
		Battery:        battery,
		IsCharging:     isCharging,
		AgentVersion:   sql.NullString{String: ptrStr(agentVersion), Valid: agentVersion != nil},
		AndroidVersion: sql.NullString{String: ptrStr(androidVersion), Valid: androidVersion != nil},
	})
	if errors.Is(err, sql.ErrNoRows) {
		return false, apperr.ErrNotFound
	}
	return online, postgres.WrapUnavailable(err)
}

func ptrStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (r *DeviceRepo) SetOnline(ctx context.Context, id, connID uuid.UUID, instanceID string) error {
	return postgres.WrapUnavailable(r.q.SetDeviceOnline(ctx, sqlcdb.SetDeviceOnlineParams{
		ID:               id,
		OnlineConnID:     uuid.NullUUID{UUID: connID, Valid: true},
		OnlineInstanceID: sql.NullString{String: instanceID, Valid: instanceID != ""},
	}))
}

// SetOffline возвращает false, когда устройство уже держит другое соединение —
// для вызывающего это не ошибка, а штатный исход переезда между инстансами.
func (r *DeviceRepo) SetOffline(ctx context.Context, id, connID uuid.UUID) (bool, error) {
	n, err := r.q.SetDeviceOffline(ctx, sqlcdb.SetDeviceOfflineParams{
		ID:           id,
		OnlineConnID: uuid.NullUUID{UUID: connID, Valid: true},
	})
	if err != nil {
		return false, postgres.WrapUnavailable(err)
	}
	return n == 1, nil
}

// FindByAndroidID ищет физическую строку devices по android_id — единственному, не
// привязанному к аккаунту identity устройства в новой модели (см. legacyBuggyAndroidID
// исключение в service/devices.go).
func (r *DeviceRepo) FindByAndroidID(ctx context.Context, androidID string) (*entity.Device, error) {
	row, err := r.q.FindDeviceByAndroidID(ctx, sql.NullString{String: androidID, Valid: true})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperr.ErrNotFound
		}
		return nil, postgres.WrapUnavailable(err)
	}
	return mapDeviceByAndroidIDRow(row), nil
}

// SetOwner переставляет devices.user_id — nil означает "отвязано, но не удалено".
func (r *DeviceRepo) SetOwner(ctx context.Context, deviceID uuid.UUID, userID *uuid.UUID) error {
	return postgres.WrapUnavailable(r.q.SetDeviceOwner(ctx, sqlcdb.SetDeviceOwnerParams{
		ID:     deviceID,
		UserID: ptrToNullUUID(userID),
	}))
}

// FindUserIDByDeviceID возвращает текущего владельца устройства (nil — отвязано).
// Используется во внутренних, уже аутентифицированных по device_token путях (heartbeat).
func (r *DeviceRepo) FindUserIDByDeviceID(ctx context.Context, deviceID uuid.UUID) (*uuid.UUID, error) {
	userID, err := r.q.GetDeviceUserID(ctx, deviceID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperr.ErrNotFound
		}
		return nil, postgres.WrapUnavailable(err)
	}
	return nullUUIDToPtr(userID), nil
}

func (r *DeviceRepo) GetStatsSummary(ctx context.Context, userID uuid.UUID) (entity.DeviceStatsSummary, error) {
	row, err := r.q.GetDeviceStatsSummary(ctx, userID)
	if err != nil {
		return entity.DeviceStatsSummary{}, postgres.WrapUnavailable(err)
	}
	return entity.DeviceStatsSummary{
		Total:        row.Total,
		Online:       row.Online,
		TotalQueue:   row.TotalQueue,
		TotalBacklog: row.TotalBacklog,
		HeldBacklog:  row.HeldBacklog,
	}, nil
}

func (r *DeviceRepo) GetMinBatteryDevice(ctx context.Context, userID uuid.UUID) (*entity.MinBatteryDevice, error) {
	row, err := r.q.GetMinBatteryDevice(ctx, uuid.NullUUID{UUID: userID, Valid: true})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, postgres.WrapUnavailable(err)
	}
	return &entity.MinBatteryDevice{
		ID:      row.ID,
		Name:    row.Name,
		Battery: int32(row.Battery),
	}, nil
}

func (r *DeviceRepo) FindWebhookInfo(ctx context.Context, id uuid.UUID) (*entity.Device, error) {
	row, err := r.q.FindDeviceWebhookInfo(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperr.ErrNotFound
	}
	if err != nil {
		return nil, postgres.WrapUnavailable(err)
	}
	d := &entity.Device{
		ID:             row.ID,
		Status:         entity.DeviceStatus(row.Status),
		OnlineConnID:   nullUUIDToPtr(row.OnlineConnID),
		UserID:         nullUUIDToPtr(row.UserID),
		ShortID:        row.ShortID,
		Name:           row.Name,
		DefaultSimID:   nullUUIDToPtr(row.DefaultSimID),
		AgentVersion:   nullStringToPtr(row.AgentVersion),
		AndroidVersion: nullStringToPtr(row.AndroidVersion),
		SimList:        make([]entity.SimInfo, 0),
	}
	sims, err := r.q.GetSimsByDeviceID(ctx, uuid.NullUUID{UUID: id, Valid: true})
	if err != nil {
		return nil, postgres.WrapUnavailable(err)
	}
	for _, sim := range sims {
		slot := 0
		if sim.Slot.Valid {
			slot = int(sim.Slot.Int32)
		}
		d.SimList = append(d.SimList, entity.SimInfo{ID: sim.ID.String(), Slot: slot, Operator: sim.Operator,
			CarrierID: nullInt32ToPtr(sim.CarrierID), PhoneNumber: nullStringToPtr(sim.PhoneNumber)})
	}
	return d, nil
}

func (r *DeviceRepo) LockForWebhook(ctx context.Context, id uuid.UUID) error {
	_, err := r.q.LockDeviceForWebhook(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return apperr.ErrNotFound
	}
	return postgres.WrapUnavailable(err)
}

func (r *DeviceRepo) MarkReady(ctx context.Context, deviceID, userID, connID uuid.UUID, instanceID string) (bool, error) {
	n, err := r.q.MarkDeviceReady(ctx, sqlcdb.MarkDeviceReadyParams{DeviceID: deviceID,
		UserID: uuid.NullUUID{UUID: userID, Valid: true}, ConnID: uuid.NullUUID{UUID: connID, Valid: true}, InstanceID: sql.NullString{String: instanceID, Valid: true}})
	return n == 1, postgres.WrapUnavailable(err)
}
