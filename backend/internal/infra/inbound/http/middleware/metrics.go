package middleware

import (
	"strconv"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common/metrics"
	"github.com/gin-gonic/gin"
)

// Metrics пишет длительность запроса по шаблону маршрута: /sms/:sms_id — одна линия на
// графике, а не по линии на каждую SMS. /ws и /events — долгоживущие соединения: их
// «длительность» — время жизни сокета, в гистограмме задержек она только мешает.
func Metrics() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		route := c.FullPath()
		switch route {
		case "/ws", "/events":
			return
		case "":
			route = "unmatched"
		}
		metrics.HTTPRequestDuration.
			WithLabelValues(c.Request.Method, route, strconv.Itoa(c.Writer.Status())).
			Observe(time.Since(start).Seconds())
	}
}
