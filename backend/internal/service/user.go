package service

import (
	"context"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

var validUnbindStrategies = map[string]bool{"reassign": true, "cancel": true, "hold": true}

type UnbindStrategyRepository interface {
	GetUnbindStrategy(ctx context.Context, userID uuid.UUID) (string, error)
	UpdateUnbindStrategy(ctx context.Context, userID uuid.UUID, strategy string) error
}

type UserService struct {
	repo UnbindStrategyRepository
	log  *zap.Logger
}

func NewUserService(repo UnbindStrategyRepository, log *zap.Logger) *UserService {
	return &UserService{repo: repo, log: log.Named("user-service")}
}

func (s *UserService) GetUnbindStrategy(ctx context.Context, userID uuid.UUID) (string, error) {
	return s.repo.GetUnbindStrategy(ctx, userID)
}

func (s *UserService) UpdateUnbindStrategy(ctx context.Context, userID uuid.UUID, strategy string) error {
	if !validUnbindStrategies[strategy] {
		return apperr.ErrInvalidUnbindStrategy
	}
	return s.repo.UpdateUnbindStrategy(ctx, userID, strategy)
}
