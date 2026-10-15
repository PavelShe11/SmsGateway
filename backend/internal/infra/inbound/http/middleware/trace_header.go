package middleware

import (
	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/otel/trace"
)

// TraceHeader отдаёт клиенту trace_id запроса в X-Trace-Id: его видно в консоли браузера, и по нему
// поддержка находит запрос в логах и Tempo. Заголовок ставится до хендлера — попадает и в ответы с ошибкой.
func TraceHeader() gin.HandlerFunc {
	return func(c *gin.Context) {
		if sc := trace.SpanContextFromContext(c.Request.Context()); sc.IsValid() {
			c.Header("X-Trace-Id", sc.TraceID().String())
		}
		c.Next()
	}
}
