package middleware

import (
	"context"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type ApiKeyValidator interface {
	ValidateApiKey(ctx context.Context, apiKey string) (*entity.ApiKey, error)
}

// ApiKeyAuth кладёт user_id в контекст при валидном X-Api-Key. Решение
// "достаточно ли этого" — explicit-проверка в хендлере.
func ApiKeyAuth(svc ApiKeyValidator, log *zap.Logger) gin.HandlerFunc {
	log = log.Named("api-key-auth")
	return func(c *gin.Context) {
		apiKey := c.GetHeader("X-Api-Key")
		if apiKey == "" {
			log.Debug("no API key header")
			c.Next()
			return
		}
		key, err := svc.ValidateApiKey(c.Request.Context(), apiKey)
		if err != nil {
			log.Debug("API key validation failed", zap.Error(err))
			c.Next()
			return
		}
		c.Set("user_id", key.UserID)
		c.Next()
	}
}
