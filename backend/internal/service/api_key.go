package service

import (
	"context"
	"fmt"
	"github.com/PavelShe11/SmsGateway/backend/utils/logger"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type ApiKeyRepository interface {
	FindByKeyHash(ctx context.Context, keyHash string) (*entity.ApiKey, error)
	FindAllByUserID(ctx context.Context, userID uuid.UUID) ([]*entity.ApiKey, error)
	Create(ctx context.Context, id, userID uuid.UUID, name, keyHash string) (*entity.ApiKey, error)
	SetActive(ctx context.Context, id, userID uuid.UUID, isActive bool) error
	UpdateLastUsedAt(ctx context.Context, id uuid.UUID) error
	Delete(ctx context.Context, id, userID uuid.UUID) error
}

type ApiKeyService struct {
	apiKeyRepo ApiKeyRepository
	log        *zap.Logger
}

func NewApiKeyService(apiKeyRepo ApiKeyRepository, log *zap.Logger) *ApiKeyService {
	return &ApiKeyService{apiKeyRepo: apiKeyRepo, log: log.Named("api-key-service")}
}

// Интервал должен совпадать с условием UpdateApiKeyLastUsedAt в queries/api_keys.sql.
const apiKeyLastUsedInterval = 4 * time.Hour

func (s *ApiKeyService) ValidateApiKey(ctx context.Context, apiKey string) (*entity.ApiKey, error) {
	keyHash := HashSHA256(apiKey)
	key, err := s.apiKeyRepo.FindByKeyHash(ctx, keyHash)
	if err != nil {
		return nil, err
	}
	if !key.IsActive {
		return nil, apperr.ErrApiKeyInactive
	}
	if key.LastUsedAt != nil && time.Since(*key.LastUsedAt) < apiKeyLastUsedInterval {
		return key, nil
	}
	go func() {
		updateCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := s.apiKeyRepo.UpdateLastUsedAt(updateCtx, key.ID); err != nil {
			logger.Ctx(ctx, s.log).Warn("update api key last_used_at failed", zap.Error(err))
		}
	}()
	return key, nil
}

func (s *ApiKeyService) ListApiKeys(ctx context.Context, userID uuid.UUID) ([]*entity.ApiKey, error) {
	return s.apiKeyRepo.FindAllByUserID(ctx, userID)
}

// CreateApiKey генерирует новый API-ключ, сохраняет только хеш, возвращает открытое значение ключа
// (показывается пользователю единожды).
func (s *ApiKeyService) CreateApiKey(ctx context.Context, userID uuid.UUID, name string) (*entity.ApiKey, string, error) {
	plainKey, err := generateToken()
	if err != nil {
		return nil, "", fmt.Errorf("generate api key: %w", err)
	}
	keyHash := HashSHA256(plainKey)
	id := uuid.New()
	apiKey, err := s.apiKeyRepo.Create(ctx, id, userID, name, keyHash)
	if err != nil {
		logger.Ctx(ctx, s.log).Error("failed to save api key", zap.Error(err))
		return nil, "", fmt.Errorf("save api key: %w", err)
	}
	return apiKey, plainKey, nil
}

func (s *ApiKeyService) SetActive(ctx context.Context, id, userID uuid.UUID, isActive bool) error {
	return s.apiKeyRepo.SetActive(ctx, id, userID, isActive)
}

func (s *ApiKeyService) Delete(ctx context.Context, id, userID uuid.UUID) error {
	return s.apiKeyRepo.Delete(ctx, id, userID)
}
