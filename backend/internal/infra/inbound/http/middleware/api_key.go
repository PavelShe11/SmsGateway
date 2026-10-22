package middleware

import (
	"context"
	"errors"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common"
	"github.com/PavelShe11/SmsGateway/backend/utils/logger"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type ApiKeyValidator interface {
	ValidateApiKey(ctx context.Context, apiKey string) (*entity.ApiKey, error)
}

// ApiKeyAuth кладёт user_id в контекст при валидном X-Api-Key. Решение
// "достаточно ли этого" — explicit-проверка в хендлере.
// Сбой самой проверки прерывает запрос: 401 клиенты понимают как отзыв доступа — агент
// отвязывается, панель разлогинивает.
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
			if errors.Is(err, apperr.ErrNotFound) || errors.Is(err, apperr.ErrApiKeyInactive) {
				log.Debug("API key validation failed", zap.Error(err))
				c.Next()
				return
			}
			logger.Ctx(c.Request.Context(), log).Error("API key check failed", zap.Error(err))
			common.RespondUnexpectedError(c, err)
			c.Abort()
			return
		}
		c.Set("user_id", key.UserID)
		c.Set(limitKeyCtx, "apikey:"+key.UserID.String())
		c.Next()
	}
}
