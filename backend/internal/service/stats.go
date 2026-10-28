package service

import (
	"context"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"
)

type StatsRepository interface {
	CountIncomingForPeriod(ctx context.Context, userID uuid.UUID, since time.Time) (int64, error)
	CountOutgoingForPeriod(ctx context.Context, userID uuid.UUID, since time.Time) (OutgoingCounters, error)
}

type StatsDeviceRepository interface {
	GetStatsSummary(ctx context.Context, userID uuid.UUID) (entity.DeviceStatsSummary, error)
	GetMinBatteryDevice(ctx context.Context, userID uuid.UUID) (*entity.MinBatteryDevice, error)
	FindForDashboard(ctx context.Context, userID uuid.UUID, limit int32) ([]*entity.Device, error)
}

// StatsUserRepository — стратегия отвязки: от неё зависит, показывать ли Held.
type StatsUserRepository interface {
	GetUnbindStrategy(ctx context.Context, userID uuid.UUID) (string, error)
}

type DeviceStats struct {
	Total        int32
	Online       int32
	TotalQueue   int32
	TotalBacklog int32
	HeldBacklog  int32
	MinBattery   *entity.MinBatteryDevice
	// UnbindStrategy — стратегия отвязки аккаунта. Плитка Held видна при hold или пока
	// HeldBacklog > 0: SMS, застрявшие с прошлого hold, смена стратегии не отпускает.
	UnbindStrategy string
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
	userRepo   StatsUserRepository
}

func NewStatsService(smsRepo StatsRepository, deviceRepo StatsDeviceRepository, userRepo StatsUserRepository) *StatsService {
	return &StatsService{smsRepo: smsRepo, deviceRepo: deviceRepo, userRepo: userRepo}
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

// Devices — часть дашборда «Устройства»: сводка и первые limit телефонов в порядке дашборда
// (см. ListDashboardDevices). limit = 0 — только сводка: её берёт статус-бар панели.
func (s *StatsService) Devices(ctx context.Context, userID uuid.UUID, limit int32) (DeviceStats, []*entity.Device, error) {
	g, ctx := errgroup.WithContext(ctx)
	var stats DeviceStats
	g.Go(func() error{
		var err error
		stats, err = s.deviceStats(ctx, userID)
		if err != nil {
			return err
		}
		return nil
	})

	var devices []*entity.Device
	g.Go(func() error {
		var err error
		devices, err = s.deviceRepo.FindForDashboard(ctx, userID, limit)
		if err != nil {
			return err
		}
		return nil
	})
	
	if err := g.Wait(); err != nil {
		return DeviceStats{}, nil, err
	}

	if limit == 0 {
		return stats, nil, nil
	}

	return stats, devices, nil
}

func (s *StatsService) deviceStats(ctx context.Context, userID uuid.UUID) (DeviceStats, error) {
	g, ctx := errgroup.WithContext(ctx)

	var summary entity.DeviceStatsSummary
	g.Go(func() error {
		var err error
		summary, err = s.deviceRepo.GetStatsSummary(ctx, userID)
		if err != nil {
			return err
		}
		return nil
	})

	var minBattery *entity.MinBatteryDevice
	g.Go(func() error {
		var err error
		minBattery, err = s.deviceRepo.GetMinBatteryDevice(ctx, userID)
		if err != nil {
			return err
		}
		return nil
	})

	var strategy string
	g.Go(func() error {
		var err error
		strategy, err = s.userRepo.GetUnbindStrategy(ctx, userID)
		if err != nil {
			return err
		}
		return nil
	})

	if err := g.Wait(); err != nil {
		return DeviceStats{}, err
	}

	return DeviceStats{
		UnbindStrategy: strategy,
		Total:          summary.Total,
		Online:         summary.Online,
		TotalQueue:     summary.TotalQueue,
		TotalBacklog:   summary.TotalBacklog,
		HeldBacklog:    summary.HeldBacklog,
		MinBattery:     minBattery,
	}, nil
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
