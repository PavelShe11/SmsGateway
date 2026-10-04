package repo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/PavelShe11/SmsGateway/backend/internal/service"
	"github.com/PavelShe11/SmsGateway/backend/internal/service/balancer"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

type DispatchRepo struct{ db *sqlx.DB }

func NewDispatchRepo(db *sqlx.DB) *DispatchRepo { return &DispatchRepo{db: db} }

// WithUserLock — единственный вход в проход. Лок берётся ПЕРВОЙ строкой транзакции:
// всё, что делается до него, делается вне защиты. Под локом — только выборка, подсчёт
// мест и фиксация выдачи, без сетевых вызовов (§7).
func (r *DispatchRepo) WithUserLock(ctx context.Context, userID uuid.UUID, fn func(service.DispatchStore) error) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin dispatch tx: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op после успешного Commit

	q := sqlcdb.New(tx)
	if err := q.LockUserDispatch(ctx, userID.String()); err != nil {
		return fmt.Errorf("lock user dispatch: %w", err)
	}
	if err := fn(&dispatchStore{q: q}); err != nil {
		return err
	}
	return tx.Commit()
}

type dispatchStore struct{ q *sqlcdb.Queries }

// mapBalancerCandidateRow — тот же маппинг, что mapDeviceListRow (device_repo.go), но без
// backlog: проходу он не нужен, а SimList не догружается — ни одна стратегия по нему не
// решает, а адресацию по SIM проверяет предикат подбора через sims.device_id (§6).
func mapBalancerCandidateRow(row sqlcdb.FindBalancerCandidatesRow) *entity.Device {
	d := &entity.Device{
		ID:             row.ID,
		UserID:         nullUUIDToPtr(row.UserID),
		Name:           row.Name,
		ShortID:        row.ShortID,
		IsActive:       row.IsActive,
		DefaultSimID:   nullUUIDToPtr(row.DefaultSimID),
		Battery:        row.Battery,
		IsCharging:     row.IsCharging,
		IsOnline:       row.IsOnline,
		QueueCapacity:  row.QueueCapacity,
		BalancerWeight: row.BalancerWeight,
		Queue:          row.Queue,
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

// Candidates отдаёт обычные *entity.Device — тем же маппингом, что и остальные выборки
// устройств. Источник — БД, а не hub.ConnectedDevicesForUser: тот process-local и в
// multi-instance покажет лишь часть парка (§7).
func (s *dispatchStore) Candidates(ctx context.Context, userID uuid.UUID) ([]*entity.Device, error) {
	rows, err := s.q.FindBalancerCandidates(ctx, uuid.NullUUID{UUID: userID, Valid: true})
	if err != nil {
		return nil, err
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
func (s *dispatchStore) PendingQueue(ctx context.Context, userID uuid.UUID, limit int32) ([]*service.PendingSms, error) {
	rows, err := s.q.FindPendingSmsForUser(ctx, sqlcdb.FindPendingSmsForUserParams{UserID: userID, Limit: limit})
	if err != nil {
		return nil, err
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
func (s *dispatchStore) Claim(ctx context.Context, smsID, deviceID uuid.UUID) (bool, error) {
	n, err := s.q.ClaimSmsForDevice(ctx, sqlcdb.ClaimSmsForDeviceParams{
		AssignedDeviceID: uuid.NullUUID{UUID: deviceID, Valid: true},
		ID:               smsID,
	})
	if err != nil {
		return false, err
	}
	return n == 1, nil
}

func (s *dispatchStore) Strategy(ctx context.Context, userID uuid.UUID) (string, error) {
	return s.q.GetBalancerStrategy(ctx, userID)
}

// Реализация balancer.StateStore — шесть прямых методов, по паре на таблицу. Ни одного
// ветвления: какую пару звать, решает сам балансировщик, а его выбрала фабрика.
// Отсутствие строки означает «круг ещё не начинался», а не ошибку.
func (s *dispatchStore) LoadRotation(ctx context.Context, userID uuid.UUID) (balancer.Rotation, error) {
	lastDeviceID, err := s.q.GetRoundRobinState(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return balancer.Rotation{}, nil
	}
	if err != nil {
		return balancer.Rotation{}, err
	}
	return balancer.Rotation{LastDeviceID: nullUUIDToPtr(lastDeviceID)}, nil
}

func (s *dispatchStore) SaveRotation(ctx context.Context, userID uuid.UUID, st balancer.Rotation) error {
	return s.q.SaveRoundRobinState(ctx, sqlcdb.SaveRoundRobinStateParams{
		UserID: userID, LastDeviceID: ptrToNullUUID(st.LastDeviceID),
	})
}

func (s *dispatchStore) LoadNativeWeight(ctx context.Context, userID uuid.UUID) (balancer.NativeWeight, error) {
	row, err := s.q.GetNativeWeightState(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return balancer.NativeWeight{}, nil
	}
	if err != nil {
		return balancer.NativeWeight{}, err
	}
	return balancer.NativeWeight{
		Rotation: balancer.Rotation{LastDeviceID: nullUUIDToPtr(row.LastDeviceID)},
		Count:    row.CurrentCount,
	}, nil
}

func (s *dispatchStore) SaveNativeWeight(ctx context.Context, userID uuid.UUID, st balancer.NativeWeight) error {
	return s.q.SaveNativeWeightState(ctx, sqlcdb.SaveNativeWeightStateParams{
		UserID:       userID,
		LastDeviceID: ptrToNullUUID(st.LastDeviceID),
		CurrentCount: st.Count,
	})
}

func (s *dispatchStore) LoadSmoothWeights(ctx context.Context, userID uuid.UUID) (balancer.SmoothWeights, error) {
	rows, err := s.q.GetSmoothWeights(ctx, uuid.NullUUID{UUID: userID, Valid: true})
	if err != nil {
		return nil, err
	}
	weights := make(balancer.SmoothWeights, len(rows))
	for _, row := range rows {
		weights[row.DeviceID] = row.CurrentWeight
	}
	return weights, nil
}

// SaveSmoothWeights — пустая map означает, что кандидатов в проходе не было вовсе —
// писать нечего, и вставка с пустыми массивами добавила бы ноль строк вхолостую.
func (s *dispatchStore) SaveSmoothWeights(ctx context.Context, userID uuid.UUID, st balancer.SmoothWeights) error {
	if len(st) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, 0, len(st))
	weights := make([]int32, 0, len(st))
	for id, w := range st {
		ids = append(ids, id)
		weights = append(weights, w)
	}
	return s.q.SaveSmoothWeights(ctx, sqlcdb.SaveSmoothWeightsParams{
		DeviceIds: ids, Weights: weights,
	})
}
