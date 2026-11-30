package service

import (
	"context"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
)

type dashRepo struct {
	listed bool
	limit  int32
}

func (r *dashRepo) GetStatsSummary(context.Context, uuid.UUID) (entity.DeviceStatsSummary, error) {
	return entity.DeviceStatsSummary{Total: 3}, nil
}

func (r *dashRepo) GetMinBatteryDevice(context.Context, uuid.UUID) (*entity.MinBatteryDevice, error) {
	return nil, nil
}

func (r *dashRepo) FindForDashboard(_ context.Context, _ uuid.UUID, limit int32) ([]*entity.Device, error) {
	r.listed, r.limit = true, limit
	return []*entity.Device{{Name: "a"}}, nil
}

type fakeStrategy string

func (f fakeStrategy) GetUnbindStrategy(context.Context, uuid.UUID) (string, error) {
	return string(f), nil
}

// limit 0 — статус-бару нужна только сводка: список устройств не запрашивается вовсе.
func TestStatsService_Devices_ZeroLimitSkipsList(t *testing.T) {
	repo := &dashRepo{}
	svc := &StatsService{deviceRepo: repo, userRepo: fakeStrategy("reassign")}

	stats, list, err := svc.Devices(context.Background(), uuid.New(), 0)
	if err != nil {
		t.Fatalf("devices, limit 0: %v", err)
	}
	if stats.Total != 3 || list != nil || repo.listed {
		t.Fatalf("limit 0: total=%d list=%v listed=%v", stats.Total, list, repo.listed)
	}

	_, list, err = svc.Devices(context.Background(), uuid.New(), 6)
	if err != nil {
		t.Fatalf("devices, limit 6: %v", err)
	}
	if !repo.listed || repo.limit != 6 || len(list) != 1 {
		t.Fatalf("limit 6: listed=%v limit=%d list=%d", repo.listed, repo.limit, len(list))
	}
}

// Плитка Held видна при hold — стратегия едет в сводке устройств.
func TestStatsService_Devices_CarriesUnbindStrategy(t *testing.T) {
	svc := &StatsService{deviceRepo: &dashRepo{}, userRepo: fakeStrategy("hold")}

	stats, _, err := svc.Devices(context.Background(), uuid.New(), 0)
	if err != nil {
		t.Fatalf("devices: %v", err)
	}
	if stats.UnbindStrategy != "hold" {
		t.Fatalf("unbind strategy = %q, want hold", stats.UnbindStrategy)
	}
}
