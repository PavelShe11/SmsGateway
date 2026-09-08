package service

import (
	"context"
	"errors"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/service/balancer"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type fakeUnbindStrategyRepo struct {
	// Встроенный интерфейс закрывает методы, которых этому фейку не касается
	// (слепок настроек устройства): их дописывание пустыми телами каждый раз при
	// расширении UnbindStrategyRepository — чистый шум. Вызов такого метода
	// упадёт по nil, что для теста ровно то, что надо.
	UnbindStrategyRepository

	strategy string
	saved    string

	balancerStrategy string
	balancerSaved    string
}

func (f *fakeUnbindStrategyRepo) GetUnbindStrategy(ctx context.Context, userID uuid.UUID) (string, error) {
	return f.strategy, nil
}
func (f *fakeUnbindStrategyRepo) UpdateUnbindStrategy(ctx context.Context, userID uuid.UUID, strategy string) error {
	f.saved = strategy
	return nil
}
func (f *fakeUnbindStrategyRepo) GetBalancerStrategy(ctx context.Context, userID uuid.UUID) (string, error) {
	return f.balancerStrategy, nil
}
func (f *fakeUnbindStrategyRepo) UpdateBalancerStrategy(ctx context.Context, userID uuid.UUID, strategy string) error {
	f.balancerSaved = strategy
	return nil
}

func TestUpdateUnbindStrategy_RejectsUnknownValue(t *testing.T) {
	repo := &fakeUnbindStrategyRepo{}
	svc := NewUserService(repo, zap.NewNop())

	err := svc.UpdateUnbindStrategy(context.Background(), uuid.New(), "delete_immediately")

	if !errors.Is(err, apperr.ErrInvalidUnbindStrategy) {
		t.Fatalf("expected ErrInvalidUnbindStrategy, got %v", err)
	}
	if repo.saved != "" {
		t.Fatalf("repo should not be called for invalid strategy")
	}
}

func TestUpdateUnbindStrategy_AcceptsKnownValues(t *testing.T) {
	for _, s := range []string{"reassign", "cancel", "hold"} {
		repo := &fakeUnbindStrategyRepo{}
		svc := NewUserService(repo, zap.NewNop())
		if err := svc.UpdateUnbindStrategy(context.Background(), uuid.New(), s); err != nil {
			t.Fatalf("strategy %q should be valid, got %v", s, err)
		}
		if repo.saved != s {
			t.Fatalf("expected repo.saved=%q, got %q", s, repo.saved)
		}
	}
}

// Стратегия валидируется по тому же списку, что и CHECK в миграции: иначе БД вернёт
// 500 вместо внятного 400.
func TestUpdateBalancerStrategy_AcceptsAllFive(t *testing.T) {
	for _, strategy := range []string{
		balancer.Random, balancer.LeastLoaded, balancer.RoundRobin,
		balancer.WeightedRoundRobin, balancer.SmoothWeightedRoundRobin,
	} {
		repo := &fakeUnbindStrategyRepo{}
		svc := NewUserService(repo, zap.NewNop())
		if err := svc.UpdateBalancerStrategy(context.Background(), uuid.New(), strategy); err != nil {
			t.Fatalf("%s должна приниматься: %v", strategy, err)
		}
		if repo.balancerSaved != strategy {
			t.Fatalf("expected repo.balancerSaved=%q, got %q", strategy, repo.balancerSaved)
		}
	}
}

func TestUpdateBalancerStrategy_RejectsUnknown(t *testing.T) {
	repo := &fakeUnbindStrategyRepo{}
	svc := NewUserService(repo, zap.NewNop())
	if err := svc.UpdateBalancerStrategy(context.Background(), uuid.New(), "weighted_rr"); !errors.Is(err, apperr.ErrInvalidBalancerStrategy) {
		t.Fatalf("ожидалась ErrInvalidBalancerStrategy, got %v", err)
	}
	if repo.balancerSaved != "" {
		t.Fatalf("repo should not be called for invalid strategy")
	}
}

type fakeDeviceDefaultsRepo struct {
	UnbindStrategyRepository
	saved entity.DeviceDefaults
	calls int
}

func (f *fakeDeviceDefaultsRepo) UpdateDeviceDefaults(_ context.Context, _ uuid.UUID, d entity.DeviceDefaults) error {
	f.saved = d
	f.calls++
	return nil
}

// Границы те же, что у настроек самого устройства: слепок — заготовка этих настроек,
// и значение, которое EditDevice отвергнет, не должно проходить и здесь, иначе ошибка
// всплыла бы только при привязке телефона.
func TestUpdateDeviceDefaults_RejectsOutOfRange(t *testing.T) {
	cases := []struct {
		name string
		in   entity.DeviceDefaults
		want error
	}{
		{"capacity below min", entity.DeviceDefaults{QueueCapacity: 0, BalancerWeight: 1}, apperr.ErrInvalidQueueCapacity},
		{"capacity above max", entity.DeviceDefaults{QueueCapacity: 201, BalancerWeight: 1}, apperr.ErrInvalidQueueCapacity},
		{"weight below min", entity.DeviceDefaults{QueueCapacity: 30, BalancerWeight: 0}, apperr.ErrInvalidBalancerWeight},
		{"weight above max", entity.DeviceDefaults{QueueCapacity: 30, BalancerWeight: 101}, apperr.ErrInvalidBalancerWeight},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo := &fakeDeviceDefaultsRepo{}
			svc := NewUserService(repo, zap.NewNop())
			if err := svc.UpdateDeviceDefaults(context.Background(), uuid.New(), c.in); !errors.Is(err, c.want) {
				t.Fatalf("got %v, want %v", err, c.want)
			}
			if repo.calls != 0 {
				t.Fatalf("invalid defaults must not reach the repository")
			}
		})
	}
}

func TestUpdateDeviceDefaults_AcceptsBounds(t *testing.T) {
	for _, in := range []entity.DeviceDefaults{
		{IsActive: true, QueueCapacity: 1, BalancerWeight: 1},
		{IsActive: false, QueueCapacity: 200, BalancerWeight: 100},
	} {
		repo := &fakeDeviceDefaultsRepo{}
		svc := NewUserService(repo, zap.NewNop())
		if err := svc.UpdateDeviceDefaults(context.Background(), uuid.New(), in); err != nil {
			t.Fatalf("%+v must be accepted: %v", in, err)
		}
		if repo.saved != in {
			t.Fatalf("repository got %+v, want %+v", repo.saved, in)
		}
	}
}
