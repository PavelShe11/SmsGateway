package service

import (
	"context"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
)

type StatsRepository interface {
	CountByStatusForPeriod(ctx context.Context, userID uuid.UUID, from *time.Time) (map[entity.SmsStatus]int64, error)
	CountIncomingForPeriod(ctx context.Context, userID uuid.UUID, from *time.Time) (int64, error)
}

type StatsDeviceRepository interface {
	GetStatsSummary(ctx context.Context, userID uuid.UUID) (entity.DeviceStatsSummary, error)
	GetMinBatteryDevice(ctx context.Context, userID uuid.UUID) (*entity.MinBatteryDevice, error)
}

type OutgoingStats struct {
	Pending       int64
	Canceled      int64
	Processing    int64
	Sent          int64
	Delivered     int64
	SendError     int64
	DeliveryError int64
}

type DeviceStats struct {
	Total        int32
	Online       int32
	TotalQueue   int32
	TotalBacklog int32
	HeldBacklog  int32
	MinBattery   *entity.MinBatteryDevice
}

type StatsResult struct {
	Outgoing      OutgoingStats
	IncomingCount int64
	Devices       DeviceStats
}

type StatsService struct {
	smsRepo    StatsRepository
	deviceRepo StatsDeviceRepository
}

func NewStatsService(smsRepo StatsRepository, deviceRepo StatsDeviceRepository) *StatsService {
	return &StatsService{smsRepo: smsRepo, deviceRepo: deviceRepo}
}

func (s *StatsService) Get(ctx context.Context, userID uuid.UUID, period string) (StatsResult, error) {
	var from *time.Time
	if period != "all" {
		now := time.Now().UTC()
		var t time.Time
		switch period {
		case "7d":
			t = now.Add(-7 * 24 * time.Hour)
		case "30d":
			t = now.Add(-30 * 24 * time.Hour)
		default: // "24h"
			t = now.Add(-24 * time.Hour)
		}
		from = &t
	}

	byStatus, err := s.smsRepo.CountByStatusForPeriod(ctx, userID, from)
	if err != nil {
		return StatsResult{}, err
	}

	incomingCount, err := s.smsRepo.CountIncomingForPeriod(ctx, userID, from)
	if err != nil {
		return StatsResult{}, err
	}

	summary, err := s.deviceRepo.GetStatsSummary(ctx, userID)
	if err != nil {
		return StatsResult{}, err
	}

	minBattery, err := s.deviceRepo.GetMinBatteryDevice(ctx, userID)
	if err != nil {
		return StatsResult{}, err
	}

	return StatsResult{
		Outgoing: OutgoingStats{
			Pending:       byStatus[entity.SmsStatusPending],
			Canceled:      byStatus[entity.SmsStatusCanceled],
			Processing:    byStatus[entity.SmsStatusProcessing],
			Sent:          byStatus[entity.SmsStatusSent],
			Delivered:     byStatus[entity.SmsStatusDelivered],
			SendError:     byStatus[entity.SmsStatusSendError],
			DeliveryError: byStatus[entity.SmsStatusDeliveryError],
		},
		IncomingCount: incomingCount,
		Devices: DeviceStats{
			Total:        summary.Total,
			Online:       summary.Online,
			TotalQueue:   summary.TotalQueue,
			TotalBacklog: summary.TotalBacklog,
			HeldBacklog:  summary.HeldBacklog,
			MinBattery:   minBattery,
		},
	}, nil
}
