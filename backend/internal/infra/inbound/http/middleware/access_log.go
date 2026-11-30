package middleware

import (
	"time"

	"github.com/PavelShe11/SmsGateway/backend/utils/logger"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// AccessLog — строка доступа на каждый запрос в формате основного логгера. Заменяет
// текстовый gin.Logger, когда логи пишутся в JSON: иначе в Loki смешались бы два формата.
func AccessLog(log *zap.Logger) gin.HandlerFunc {
	log = log.Named("http")
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		// Traefik проверяет /health каждые 10 секунд на каждом инстансе — это шум, а не запросы.
		if c.FullPath() == "/health" {
			return
		}
		fields := []zap.Field{
			zap.String("method", c.Request.Method),
			zap.String("route", c.FullPath()),
			zap.String("path", c.Request.URL.Path),
			zap.Int("status", c.Writer.Status()),
			zap.Duration("latency", time.Since(start)),
			zap.String("client_ip", c.ClientIP()),
		}
		for _, kv := range requestInfo(c) {
			fields = append(fields, zap.String(kv[0], kv[1]))
		}
		log.Info("request", append(fields, logger.Trace(c.Request.Context())...)...)
	}
}
