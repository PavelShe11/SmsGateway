package service

import (
	"context"
	"errors"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type fakeUnbindStrategyRepo struct {
	strategy string
	saved    string
}

func (f *fakeUnbindStrategyRepo) GetUnbindStrategy(ctx context.Context, userID uuid.UUID) (string, error) {
	return f.strategy, nil
}
func (f *fakeUnbindStrategyRepo) UpdateUnbindStrategy(ctx context.Context, userID uuid.UUID, strategy string) error {
	f.saved = strategy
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
