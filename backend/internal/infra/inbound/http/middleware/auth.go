package middleware

import (
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/shared"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func Auth(sessSvc SessionValidator, apiKeySvc ApiKeyValidator, log *zap.Logger) gin.HandlerFunc {
	log = log.Named("auth")
	return func(c *gin.Context) {
		// Попытка 1: session cookie
		if token, err := c.Cookie("session"); err == nil && token != "" {
			sess, err := sessSvc.ValidateSession(c.Request.Context(), token)
			if err == nil {
				c.Set("user_id", sess.UserID)
				c.Next()
				return
			}
		}
		// Попытка 2: API key header
		if apiKey := c.GetHeader("X-Api-Key"); apiKey != "" {
			key, err := apiKeySvc.ValidateApiKey(c.Request.Context(), apiKey)
			if err == nil {
				c.Set("user_id", key.UserID)
				c.Next()
				return
			}
		}
		shared.RespondUnauthorized(c)
		c.Abort()
	}
}
