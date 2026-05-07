package middleware

import (
	"context"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/shared"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type DeviceFinder interface {
	FindByToken(ctx context.Context, token string) (*entity.Device, error)
}

func DeviceTokenAuth(svc DeviceFinder, log *zap.Logger) gin.HandlerFunc {
	log = log.Named("device-token-auth")

	return func(c *gin.Context) {
		token := c.GetHeader("X-Device-Token")
		if token == "" {
			log.Debug("no X-Device-Token header")
			shared.RespondUnauthorized(c)
			c.Abort()
			return
		}

		device, err := svc.FindByToken(c.Request.Context(), token)
		if err != nil {
			log.Debug("device token validation failed", zap.Error(err))
			shared.RespondUnauthorized(c)
			c.Abort()
			return
		}

		c.Set("device", device)
		c.Set("device_id", device.ID)
		c.Set("user_id", device.UserID)
		c.Next()
	}
}
