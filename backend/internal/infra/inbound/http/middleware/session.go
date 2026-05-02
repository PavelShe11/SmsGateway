package middleware

import (
	"context"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/shared"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// SessionValidator — минимальный интерфейс, нужный middleware.
// *service.AuthService удовлетворяет ему неявно.
type SessionValidator interface {
	ValidateSession(ctx context.Context, sessionToken string) (*entity.Session, error)
}

func SessionAuth(svc SessionValidator, log *zap.Logger) gin.HandlerFunc {
	log = log.Named("session-auth")

	return func(c *gin.Context) {
		token, err := c.Cookie("session")
		if err != nil || token == "" {
			log.Debug("no session cookie")
			shared.RespondUnauthorized(c)
			c.Abort()
			return
		}

		sess, err := svc.ValidateSession(c.Request.Context(), token)
		if err != nil {
			log.Debug("session validation failed", zap.Error(err))
			shared.RespondUnauthorized(c)
			c.Abort()
			return
		}

		c.Set("user_id", sess.UserID)
		c.Set("session_id", sess.ID)
		c.Next()
	}
}
