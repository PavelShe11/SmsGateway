package service

import (
	"context"
	"errors"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/service/balancer"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type fakeUnbindStrategyRepo struct {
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
