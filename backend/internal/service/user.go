package service

import (
	"context"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/service/balancer"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

var validUnbindStrategies = map[string]bool{
	"reassign": true, 
	"cancel": true, 
	"hold": true,
}

var validBalancerStrategies = map[string]bool{
	balancer.Random: true, 
	balancer.LeastLoaded: true, 
	balancer.RoundRobin: true,
	balancer.WeightedRoundRobin: true, 
	balancer.SmoothWeightedRoundRobin: true,
}

// UnbindStrategyRepository — имя осталось от исходной задачи (unbind-стратегия), хотя
// интерфейс с добавлением стратегии балансировки уже не только про неё: переименование
// в UserRepository столкнулось бы с одноимённым интерфейсом в service/auth.go
// (FindByEmail/Create), а единственный потребитель здесь как был, так и остался один —
// UserService.
type UnbindStrategyRepository interface {
	GetUnbindStrategy(ctx context.Context, userID uuid.UUID) (string, error)
	UpdateUnbindStrategy(ctx context.Context, userID uuid.UUID, strategy string) error
	GetBalancerStrategy(ctx context.Context, userID uuid.UUID) (string, error)
	UpdateBalancerStrategy(ctx context.Context, userID uuid.UUID, strategy string) error
	GetDeviceDefaults(ctx context.Context, userID uuid.UUID) (entity.DeviceDefaults, error)
	UpdateDeviceDefaults(ctx context.Context, userID uuid.UUID, d entity.DeviceDefaults) error
	GetHoldDegradeToReassign(ctx context.Context, userID uuid.UUID) (bool, error)
	UpdateHoldDegradeToReassign(ctx context.Context, userID uuid.UUID, enabled bool) error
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

func (s *UserService) GetBalancerStrategy(ctx context.Context, userID uuid.UUID) (string, error) {
	return s.repo.GetBalancerStrategy(ctx, userID)
}

func (s *UserService) UpdateBalancerStrategy(ctx context.Context, userID uuid.UUID, strategy string) error {
	if !validBalancerStrategies[strategy] {
		return apperr.ErrInvalidBalancerStrategy
	}
	// Состояние прежней стратегии не чистится: у каждой своя таблица, и возврат к ней
	// продолжит круг с того места, где он был брошен. Обнулять было бы хуже —
	// случайное переключение туда-обратно сбрасывало бы ротацию.
	return s.repo.UpdateBalancerStrategy(ctx, userID, strategy)
}

func (s *UserService) GetDeviceDefaults(ctx context.Context, userID uuid.UUID) (entity.DeviceDefaults, error) {
	return s.repo.GetDeviceDefaults(ctx, userID)
}

// UpdateDeviceDefaults валидирует теми же границами, что и EditDevice: слепок — это
// заготовка настроек устройства, и принимать в него значение, которое та же настройка
// на устройстве отвергнет, значило бы отложить ошибку до привязки телефона.
func (s *UserService) UpdateDeviceDefaults(ctx context.Context, userID uuid.UUID, d entity.DeviceDefaults) error {
	if d.QueueCapacity < minQueueCapacity || d.QueueCapacity > maxQueueCapacity {
		return apperr.ErrInvalidQueueCapacity
	}
	if d.BalancerWeight < minBalancerWeight || d.BalancerWeight > maxBalancerWeight {
		return apperr.ErrInvalidBalancerWeight
	}
	return s.repo.UpdateDeviceDefaults(ctx, userID, d)
}

func (s *UserService) GetHoldDegradeToReassign(ctx context.Context, userID uuid.UUID) (bool, error) {
	return s.repo.GetHoldDegradeToReassign(ctx, userID)
}

func (s *UserService) UpdateHoldDegradeToReassign(ctx context.Context, userID uuid.UUID, enabled bool) error {
	return s.repo.UpdateHoldDegradeToReassign(ctx, userID, enabled)
}
