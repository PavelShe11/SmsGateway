package middleware

import (
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/time/rate"
)

// keyedLimiter хранит один *rate.Limiter на ключ (IP или user_id).
// Паттерн "редкая запись — частое чтение": повторный запрос с уже известным
// ключом читает лимитер без блокировок — typedSyncMap (обёртка над sync.Map,
// см. sync_map.go) здесь быстрее map+Mutex. Лимитеры копятся в памяти на весь
// срок жизни процесса, без TTL и без вычистки неактивных ключей — для
// текущего трафика одного инстанса это ок.
type keyedLimiter struct {
	limiters typedSyncMap[string, *rate.Limiter]
	rps      rate.Limit
	burst    int
}

func newKeyedLimiter(rps float64, burst int) *keyedLimiter {
	return &keyedLimiter{rps: rate.Limit(rps), burst: burst}
}

// allow — true, если запрос с данным ключом укладывается в лимит.
func (kl *keyedLimiter) allow(key string) bool {
	if l, ok := kl.limiters.Load(key); ok {
		return l.Allow()
	}
	// Холодный путь: первый запрос с этим ключом. LoadOrStore атомарен —
	// если параллельная горутина уже создала лимитер для того же ключа,
	// используем её лимитер, а свой отбрасываем.
	l := rate.NewLimiter(kl.rps, kl.burst)
	actual, _ := kl.limiters.LoadOrStore(key, l)
	return actual.Allow()
}

// IPRateLimit ограничивает запросы по IP клиента. Стоит первым в цепочке,
// до auth-middleware — режет неаутентифицированный флуд до того, как сервер
// потратит CPU на bcrypt/разбор сессии. c.ClientIP() (а не r.RemoteAddr)
// учитывает доверенные прокси Gin — за Traefik в RemoteAddr был бы IP прокси.
func IPRateLimit(rps float64, burst int) gin.HandlerFunc {
	kl := newKeyedLimiter(rps, burst)
	return func(c *gin.Context) {
		if !kl.allow(c.ClientIP()) {
			common.RespondTooManyRequests(c)
			c.Abort()
			return
		}
		c.Next()
	}
}

// UserRateLimit ограничивает запросы по user_id. Должен стоять в цепочке
// ПОСЛЕ auth-middleware (ApiKeyAuth/SessionAuth), которые кладут user_id в
// контекст — без него лимитировать нечего, запрос пропускается без проверки.
func UserRateLimit(rps float64, burst int) gin.HandlerFunc {
	kl := newKeyedLimiter(rps, burst)
	return func(c *gin.Context) {
		userIDVal, exists := c.Get("user_id")
		if !exists {
			c.Next()
			return
		}
		userID := userIDVal.(uuid.UUID)
		if !kl.allow(userID.String()) {
			common.RespondTooManyRequests(c)
			c.Abort()
			return
		}
		c.Next()
	}
}
