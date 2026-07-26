package middleware

import (
	"context"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type DeviceFinder interface {
	FindByToken(ctx context.Context, token string) (*entity.Device, error)
}

// DeviceTokenAuth кладёт device/device_id/user_id в контекст при валидном
// X-Device-Token. Решение "достаточно ли этого" — explicit-проверка в хендлере.
func DeviceTokenAuth(svc DeviceFinder, log *zap.Logger) gin.HandlerFunc {
	log = log.Named("device-token-auth")

	return func(c *gin.Context) {
		token := c.GetHeader("X-Device-Token")
		if token == "" {
			log.Debug("no X-Device-Token header")
			c.Next()
			return
		}

		device, err := svc.FindByToken(c.Request.Context(), token)
		if err != nil {
			log.Debug("device token validation failed", zap.Error(err))
			c.Next()
			return
		}

		c.Set("device", device)
		c.Set("device_id", device.ID)
		c.Set("user_id", device.UserID)
		c.Next()
	}
}
