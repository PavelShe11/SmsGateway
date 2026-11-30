package repo

import (
	"context"
	"database/sql"
	"errors"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/PavelShe11/SmsGateway/backend/internal/service"
	"github.com/PavelShe11/SmsGateway/backend/internal/service/balancer"
	"github.com/google/uuid"
)

type DispatchRepo struct{ q *sqlcdb.Queries }

func NewDispatchRepo(db sqlcdb.DBTX) *DispatchRepo {
	return &DispatchRepo{q: sqlcdb.New(db)}
}

// LockUser — лок аккаунта на время прохода. Берётся первой строкой транзакции, которую
// открывает DispatchService.runPass. pg_advisory_xact_lock живёт до конца транзакции,
// поэтому вне неё он снялся бы сразу и ничего не защитил — такой вызов возвращает ошибку,
// а не проходит молча.
func (r *DispatchRepo) LockUser(ctx context.Context, userID uuid.UUID) error {
	if !postgres.InTx(ctx) {
		return errors.New("dispatch lock taken outside a transaction")
	}
	return postgres.WrapUnavailable(r.q.LockUserDispatch(ctx, userID.String()))
}

// mapBalancerCandidateRow — тот же маппинг, что mapDeviceListRow (device_repo.go), но без
// backlog: проходу он не нужен, а SimList не догружается — ни одна стратегия по нему не
// решает, а адресацию по SIM проверяет предикат подбора через sims.device_id (§6).
func mapBalancerCandidateRow(row sqlcdb.FindBalancerCandidatesRow) *entity.Device {
	d := &entity.Device{
		ID:               row.ID,
		Status:           entity.DeviceStatus(row.Status),
		OnlineConnID:     nullUUIDToPtr(row.OnlineConnID),
		OnlineInstanceID: nullStringToPtr(row.OnlineInstanceID),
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
		CreatedAt:        row.CreatedAt,
		AgentVersion:     nullStringToPtr(row.AgentVersion),
		AndroidVersion:   nullStringToPtr(row.AndroidVersion),
		AndroidID:        nullStringToPtr(row.AndroidID),
	}
	if row.LastOnlineAt.Valid {
		d.LastOnlineAt = &row.LastOnlineAt.Time
	}
	return d
}

// Candidates отдаёт обычные *entity.Device — тем же маппингом, что и остальные выборки
// устройств. Источник — БД, а не hub.ConnectedDevicesForUser: тот process-local и в
// multi-instance покажет лишь часть парка (§7).
func (r *DispatchRepo) Candidates(ctx context.Context, userID uuid.UUID) ([]*entity.Device, error) {
	rows, err := r.q.FindBalancerCandidates(ctx, uuid.NullUUID{UUID: userID, Valid: true})
	if err != nil {
		return nil, postgres.WrapUnavailable(err)
	}
	out := make([]*entity.Device, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapBalancerCandidateRow(row))
	}
	return out, nil
}

// PendingQueue — этап 4 стадии 1 (§7): очередь аккаунта целиком, FIFO, LIMIT = сумма
// ёмкостей кандидатов (бюджет считает проход, см. runPass).
// requested_sim_device_id/requested_device_lost/requested_sim_lost вычислены в самом
// запросе (FindPendingSmsForUser) — предикат подбора обязан совпадать с условием
// фиксации (§8).
func (r *DispatchRepo) PendingQueue(ctx context.Context, userID uuid.UUID, limit int32) ([]*service.PendingSms, error) {
	rows, err := r.q.FindPendingSmsForUser(ctx, sqlcdb.FindPendingSmsForUserParams{UserID: userID, Limit: limit})
	if err != nil {
		return nil, postgres.WrapUnavailable(err)
	}
	out := make([]*service.PendingSms, 0, len(rows))
	for _, row := range rows {
		sms := &entity.Sms{
			ID:                       row.ID,
			UserID:                   row.UserID,
			Message:                  row.Message,
			CorrespondentPhoneNumber: row.CorrespondentPhoneNumber,
			Status:                   entity.SmsStatus(row.Status),
			RequestedDeviceID:        nullUUIDToPtr(row.RequestedDeviceID),
			RequestedSimID:           nullUUIDToPtr(row.RequestedSimID),
			AssignedDeviceID:         nullUUIDToPtr(row.AssignedDeviceID),
			DeliveryConnID:           nullUUIDToPtr(row.DeliveryConnID),
			CreatedAt:                row.CreatedAt,
			UpdatedAt:                row.UpdatedAt,
		}
		if row.HandedAt.Valid {
			sms.HandedAt = &row.HandedAt.Time
		}
		out = append(out, &service.PendingSms{
			Sms:         sms,
			SimDeviceID: nullUUIDToPtr(row.RequestedSimDeviceID),
			DeviceLost:  row.RequestedDeviceLost.Valid && row.RequestedDeviceLost.Bool,
			SimLost:     row.RequestedSimLost.Valid && row.RequestedSimLost.Bool,
		})
	}
	return out, nil
}

// Claim — фиксация выдачи (§8), прямая обёртка над ClaimSmsForDevice.
func (r *DispatchRepo) Claim(ctx context.Context, userID, smsID, deviceID, connID uuid.UUID) (bool, error) {
	if !postgres.InTx(ctx) {
		return false, errors.New("dispatch claim taken outside a transaction")
	}
	_, err := r.q.LockReadyDevice(ctx, sqlcdb.LockReadyDeviceParams{DeviceID: deviceID, UserID: uuid.NullUUID{UUID: userID, Valid: true}, ConnID: uuid.NullUUID{UUID: connID, Valid: true}})
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, postgres.WrapUnavailable(err)
	}
	n, err := r.q.ClaimSmsForDevice(ctx, sqlcdb.ClaimSmsForDeviceParams{
		AssignedDeviceID: uuid.NullUUID{UUID: deviceID, Valid: true},
		UserID:           userID, ConnID: uuid.NullUUID{UUID: connID, Valid: true},
		ID: smsID,
	})
	if err != nil {
		return false, postgres.WrapUnavailable(err)
	}
	return n == 1, nil
}

func (r *DispatchRepo) Strategy(ctx context.Context, userID uuid.UUID) (string, error) {
	v, err := r.q.GetBalancerStrategy(ctx, userID)
	return v, postgres.WrapUnavailable(err)
}

// Реализация balancer.StateStore — шесть прямых методов, по паре на таблицу. Ни одного
// ветвления: какую пару звать, решает сам балансировщик, а его выбрала фабрика.
// Отсутствие строки означает «круг ещё не начинался», а не ошибку.
func (r *DispatchRepo) LoadRotation(ctx context.Context, userID uuid.UUID) (balancer.Rotation, error) {
	lastDeviceID, err := r.q.GetRoundRobinState(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return balancer.Rotation{}, nil
	}
	if err != nil {
		return balancer.Rotation{}, postgres.WrapUnavailable(err)
	}
	return balancer.Rotation{LastDeviceID: nullUUIDToPtr(lastDeviceID)}, nil
}

func (r *DispatchRepo) SaveRotation(ctx context.Context, userID uuid.UUID, st balancer.Rotation) error {
	return postgres.WrapUnavailable(r.q.SaveRoundRobinState(ctx, sqlcdb.SaveRoundRobinStateParams{
		UserID: userID, LastDeviceID: ptrToNullUUID(st.LastDeviceID),
	}))
}

func (r *DispatchRepo) LoadNativeWeight(ctx context.Context, userID uuid.UUID) (balancer.NativeWeight, error) {
	row, err := r.q.GetNativeWeightState(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return balancer.NativeWeight{}, nil
	}
	if err != nil {
		return balancer.NativeWeight{}, postgres.WrapUnavailable(err)
	}
	return balancer.NativeWeight{
		Rotation: balancer.Rotation{LastDeviceID: nullUUIDToPtr(row.LastDeviceID)},
		Count:    row.CurrentCount,
	}, nil
}

func (r *DispatchRepo) SaveNativeWeight(ctx context.Context, userID uuid.UUID, st balancer.NativeWeight) error {
	return postgres.WrapUnavailable(r.q.SaveNativeWeightState(ctx, sqlcdb.SaveNativeWeightStateParams{
		UserID:       userID,
		LastDeviceID: ptrToNullUUID(st.LastDeviceID),
		CurrentCount: st.Count,
	}))
}

func (r *DispatchRepo) LoadSmoothWeights(ctx context.Context, userID uuid.UUID) (balancer.SmoothWeights, error) {
	rows, err := r.q.GetSmoothWeights(ctx, uuid.NullUUID{UUID: userID, Valid: true})
	if err != nil {
		return nil, postgres.WrapUnavailable(err)
	}
	weights := make(balancer.SmoothWeights, len(rows))
	for _, row := range rows {
		weights[row.DeviceID] = row.CurrentWeight
	}
	return weights, nil
}

// SaveSmoothWeights — пустая map означает, что кандидатов в проходе не было вовсе —
// писать нечего, и вставка с пустыми массивами добавила бы ноль строк вхолостую.
func (r *DispatchRepo) SaveSmoothWeights(ctx context.Context, userID uuid.UUID, st balancer.SmoothWeights) error {
	if len(st) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, 0, len(st))
	weights := make([]int32, 0, len(st))
	for id, w := range st {
		ids = append(ids, id)
		weights = append(weights, w)
	}
	return postgres.WrapUnavailable(r.q.SaveSmoothWeights(ctx, sqlcdb.SaveSmoothWeightsParams{
		DeviceIds: ids, Weights: weights,
	}))
}

func (r *DispatchRepo) DeliveryDevices(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := r.q.FindDeliveryDevices(ctx, uuid.NullUUID{UUID: userID, Valid: true})
	return ids, postgres.WrapUnavailable(err)
}
