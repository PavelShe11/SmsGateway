package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type ApiKeyRepository interface {
	FindByKeyHash(ctx context.Context, keyHash string) (*entity.ApiKey, error)
	FindAllByUserID(ctx context.Context, userID uuid.UUID) ([]*entity.ApiKey, error)
}

type ApiKeyService struct {
	apiKeyRepo ApiKeyRepository
	log        *zap.Logger
}

func NewApiKeyService(apiKeyRepo ApiKeyRepository, log *zap.Logger) *ApiKeyService {
	return &ApiKeyService{apiKeyRepo: apiKeyRepo, log: log.Named("api-key-service")}
}

func hashSHA256(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func (s *ApiKeyService) ValidateApiKey(ctx context.Context, apiKey string) (*entity.ApiKey, error) {
	keyHash := hashSHA256(apiKey)
	key, err := s.apiKeyRepo.FindByKeyHash(ctx, keyHash)
	if err != nil {
		return nil, apperr.ErrNotFound
	}
	if !key.IsActive {
		return nil, apperr.ErrApiKeyInactive
	}
	return key, nil
}
