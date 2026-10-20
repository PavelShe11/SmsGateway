package middleware

import (
	"sync/atomic"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/time/rate"
)

// minIdleTTL — наименьший срок простоя, после которого лимитер ключа удаляется.
const minIdleTTL = 10 * time.Minute

type limiterEntry struct {
	l    *rate.Limiter
	seen atomic.Int64 // время последнего обращения, unix nano
}

// keyedLimiter хранит один *rate.Limiter на ключ (IP или user_id).
// Паттерн "редкая запись — частое чтение": повторный запрос с уже известным
// ключом читает лимитер без блокировок — typedSyncMap (обёртка над sync.Map,
// см. sync_map.go) здесь быстрее map+Mutex.
//
// Неактивные ключи вычищаются: запись, к которой не обращались дольше ttl,
// удаляется. ttl не меньше времени, за которое ведро наполняется целиком, поэтому
// заново созданный лимитер неотличим от удалённого. Вычистка идёт попутно при
// создании нового ключа — отдельной горутины нет.
type keyedLimiter struct {
	limiters typedSyncMap[string, *limiterEntry]
	rps      rate.Limit
	burst    int
	ttl      time.Duration
	sweptAt  atomic.Int64
	now      func() time.Time
}

func newKeyedLimiter(rps float64, burst int) *keyedLimiter {
	ttl := minIdleTTL
	if refill := time.Duration(float64(burst) / rps * 2 * float64(time.Second)); refill > ttl {
		ttl = refill
	}
	kl := &keyedLimiter{rps: rate.Limit(rps), burst: burst, ttl: ttl, now: time.Now}
	kl.sweptAt.Store(kl.now().UnixNano())
	return kl
}

// allow — true, если запрос с данным ключом укладывается в лимит.
func (kl *keyedLimiter) allow(key string) bool {
	now := kl.now().UnixNano()
	if e, ok := kl.limiters.Load(key); ok {
		e.seen.Store(now)
		return e.l.Allow()
	}
	// Холодный путь: первый запрос с этим ключом. LoadOrStore атомарен —
	// если параллельная горутина уже создала лимитер для того же ключа,
	// используем её лимитер, а свой отбрасываем.
	e := &limiterEntry{l: rate.NewLimiter(kl.rps, kl.burst)}
	e.seen.Store(now)
	actual, _ := kl.limiters.LoadOrStore(key, e)
	kl.sweep(now)
	return actual.l.Allow()
}

// sweep удаляет простаивающие ключи; не чаще раза за ttl/2.
func (kl *keyedLimiter) sweep(now int64) {
	last := kl.sweptAt.Load()
	if now-last < int64(kl.ttl/2) || !kl.sweptAt.CompareAndSwap(last, now) {
		return
	}
	kl.limiters.Range(func(key string, e *limiterEntry) bool {
		if now - e.seen.Load() > int64(kl.ttl) {
			kl.limiters.Delete(key)
		}
		return true
	})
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
