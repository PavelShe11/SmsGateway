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

type DeviceFinder interface {
	FindByToken(ctx context.Context, token string) (*entity.Device, *entity.DeviceSession, error)
}

// DeviceTokenAuth кладёт device/device_id/user_id в контекст при валидном
// X-Device-Token. Решение "достаточно ли этого" — explicit-проверка в хендлере.
// Сбой самой проверки прерывает запрос: 401 клиенты понимают как отзыв доступа — агент
// отвязывается, панель разлогинивает.
func DeviceTokenAuth(svc DeviceFinder, log *zap.Logger) gin.HandlerFunc {
	log = log.Named("device-token-auth")

	return func(c *gin.Context) {
		token := c.GetHeader("X-Device-Token")
		if token == "" {
			log.Debug("no X-Device-Token header")
			c.Next()
			return
		}

		device, session, err := svc.FindByToken(c.Request.Context(), token)
		if err != nil {
			if errors.Is(err, apperr.ErrNotFound) {
				log.Debug("device token validation failed", zap.Error(err))
				c.Next()
				return
			}
			logger.Ctx(c.Request.Context(), log).Error("device token check failed", zap.Error(err))
			common.RespondUnexpectedError(c, err)
			c.Abort()
			return
		}

		c.Set("device", device)
		c.Set("device_session", session)
		c.Set("device_id", device.ID)
		// WHY: авторизация PATCH всегда идёт по фиксированному user_id сессии, не по текущему
		// (возможно, уже другому или nil) владельцу устройства.
		c.Set("user_id", session.UserID)
		// Корзина по device_id, а не по user_id: у аккаунта устройств много, и они не должны
		// делить лимит.
		c.Set(limitKeyCtx, "device:"+device.ID.String())
		c.Next()
	}
}
