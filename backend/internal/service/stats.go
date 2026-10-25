package service

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
)

type StatsRepository interface {
	CountIncomingForPeriod(ctx context.Context, userID uuid.UUID, since time.Time) (int64, error)
	CountOutgoingForPeriod(ctx context.Context, userID uuid.UUID, since time.Time) (OutgoingCounters, error)
}

type StatsDeviceRepository interface {
	GetStatsSummary(ctx context.Context, userID uuid.UUID) (entity.DeviceStatsSummary, error)
	GetMinBatteryDevice(ctx context.Context, userID uuid.UUID) (*entity.MinBatteryDevice, error)
	FindAllByUserID(ctx context.Context, userID uuid.UUID) ([]*entity.Device, error)
}

type DeviceStats struct {
	Total        int32
	Online       int32
	TotalQueue   int32
	TotalBacklog int32
	HeldBacklog  int32
	MinBattery   *entity.MinBatteryDevice
}

// OutgoingCounters — плитки исходящих SMS дашборда. *Now — сколько SMS в статусе сейчас,
// *Passed — сколько вошло в статус за период. У терминальных статусов только второе: из них
// не уходят, и «сейчас» копилось бы всё время. Порядок полей совпадает с колонками
// CountOutgoingForPeriod: репозиторий конвертирует строку напрямую.
type OutgoingCounters struct {
	PendingNow       int64
	ProcessingNow    int64
	SentNow          int64
	PendingPassed    int64
	ProcessingPassed int64
	SentPassed       int64
	Canceled         int64
	Delivered        int64
	SendError        int64
	DeliveryError    int64
}

type StatsService struct {
	smsRepo    StatsRepository
	deviceRepo StatsDeviceRepository
}

func NewStatsService(smsRepo StatsRepository, deviceRepo StatsDeviceRepository) *StatsService {
	return &StatsService{smsRepo: smsRepo, deviceRepo: deviceRepo}
}

// OutgoingCounters — плитки исходящих SMS дашборда за период (24h, 7d, 30d, all).
func (s *StatsService) OutgoingCounters(ctx context.Context, userID uuid.UUID, period string) (OutgoingCounters, error) {
	since := periodStart(period)
	return s.smsRepo.CountOutgoingForPeriod(ctx, userID, since)
}

// IncomingCount — сколько входящих SMS получено за период. Независим от исходящих: у входящих
// свой запрос (индекс idx_sms_incoming_user_created) и свой жизненный цикл.
func (s *StatsService) IncomingCount(ctx context.Context, userID uuid.UUID, period string) (int64, error) {
	return s.smsRepo.CountIncomingForPeriod(ctx, userID, periodStart(period))
}

// Devices — часть дашборда «Устройства»: сводка и телефоны в порядке dashboardOrder.
func (s *StatsService) Devices(ctx context.Context, userID uuid.UUID) (DeviceStats, []*entity.Device, error) {
	stats, err := s.deviceStats(ctx, userID)
	if err != nil {
		return DeviceStats{}, nil, err
	}
	devices, err := s.deviceRepo.FindAllByUserID(ctx, userID)
	if err != nil {
		return DeviceStats{}, nil, err
	}
	slices.SortStableFunc(devices, dashboardOrder)
	return stats, devices, nil
}

func (s *StatsService) deviceStats(ctx context.Context, userID uuid.UUID) (DeviceStats, error) {
	summary, err := s.deviceRepo.GetStatsSummary(ctx, userID)
	if err != nil {
		return DeviceStats{}, err
	}
	minBattery, err := s.deviceRepo.GetMinBatteryDevice(ctx, userID)
	if err != nil {
		return DeviceStats{}, err
	}
	return DeviceStats{
		Total:        summary.Total,
		Online:       summary.Online,
		TotalQueue:   summary.TotalQueue,
		TotalBacklog: summary.TotalBacklog,
		HeldBacklog:  summary.HeldBacklog,
		MinBattery:   minBattery,
	}, nil
}

// dashboardOrder — порядок телефонов на дашборде: больше очередь — выше; при равной очереди
// онлайн выше офлайна, а среди онлайн меньше заряд — выше (его скоро ставить на зарядку).
// Офлайн по заряду не сравниваются: их заряд устарел, панель его не показывает. Равные
// сохраняют порядок репозитория (created_at DESC) — строки не прыгают между запросами.
func dashboardOrder(a, b *entity.Device) int {
	if c := cmp.Compare(b.Queue, a.Queue); c != 0 {
		return c
	}
	if a.IsOnline != b.IsOnline {
		if a.IsOnline {
			return -1
		}
		return 1
	}
	if a.IsOnline {
		return cmp.Compare(a.Battery, b.Battery)
	}
	return 0
}

// periodStart — начало периода. Для "all" — нулевое время (0001-01-01): запросы сравнивают
// с ним через >=, и под него попадает всё.
func periodStart(period string) time.Time {
	now := time.Now().UTC()
	switch period {
	case "all":
		return time.Time{}
	case "7d":
		return now.Add(-7 * 24 * time.Hour)
	case "30d":
		return now.Add(-30 * 24 * time.Hour)
	default: // "24h"
		return now.Add(-24 * time.Hour)
	}
}
