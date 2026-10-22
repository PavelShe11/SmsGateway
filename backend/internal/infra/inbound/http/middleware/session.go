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

// SessionValidator — минимальный интерфейс, нужный middleware.
// *service.AuthService удовлетворяет ему неявно.
type SessionValidator interface {
	ValidateSession(ctx context.Context, sessionToken string) (*entity.Session, error)
}

// SessionAuth кладёт user_id/session_id в контекст при валидном session
// cookie. Решение "достаточно ли этого" — explicit-проверка в хендлере.
// Сбой самой проверки прерывает запрос: 401 клиенты понимают как отзыв доступа — агент
// отвязывается, панель разлогинивает.
func SessionAuth(svc SessionValidator, log *zap.Logger) gin.HandlerFunc {
	log = log.Named("session-auth")

	return func(c *gin.Context) {
		token, err := c.Cookie("session")
		if err != nil || token == "" {
			log.Debug("no session cookie")
			c.Next()
			return
		}

		sess, err := svc.ValidateSession(c.Request.Context(), token)
		if err != nil {
			if errors.Is(err, apperr.ErrSessionExpired) {
				log.Debug("session validation failed", zap.Error(err))
				c.Next()
				return
			}
			logger.Ctx(c.Request.Context(), log).Error("session check failed", zap.Error(err))
			common.RespondUnexpectedError(c, err)
			c.Abort()
			return
		}

		c.Set("user_id", sess.UserID)
		c.Set(limitKeyCtx, "session:"+sess.UserID.String())
		c.Set("session_id", sess.ID)
		c.Next()
	}
}
