package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func TestKeyedLimiter_AllowsBurstThenBlocks(t *testing.T) {
	kl := newKeyedLimiter(1, 3)

	for i := 0; i < 3; i++ {
		if !kl.allow("k1") {
			t.Fatalf("request %d: expected allow within burst", i)
		}
	}
	if kl.allow("k1") {
		t.Fatal("expected 4th request to exceed burst")
	}
}

func TestKeyedLimiter_KeysAreIndependent(t *testing.T) {
	kl := newKeyedLimiter(1, 1)

	if !kl.allow("a") {
		t.Fatal("expected first request for key a to be allowed")
	}
	if !kl.allow("b") {
		t.Fatal("key b must not be affected by key a's limiter")
	}
}

func TestIPRateLimit_BlocksAfterBurstBySameIP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	g := gin.New()
	g.Use(IPRateLimit(1, 2))
	g.GET("/ping", func(c *gin.Context) { c.Status(http.StatusOK) })

	do := func() int {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/ping", nil)
		r.RemoteAddr = "203.0.113.1:1234"
		g.ServeHTTP(w, r)
		return w.Code
	}

	for i := 0; i < 2; i++ {
		if code := do(); code != http.StatusOK {
			t.Fatalf("request %d: got %d, want 200", i, code)
		}
	}
	if code := do(); code != http.StatusTooManyRequests {
		t.Fatalf("got %d, want 429", code)
	}
}

// user_id без limitKeyCtx — способ входа забыл положить ключ: запрос не остаётся без лимита,
// а попадает в общую корзину аккаунта.
func TestUserRateLimit_BlocksAfterBurstBySameUser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	userID := uuid.New()
	g := gin.New()
	g.Use(func(c *gin.Context) {
		c.Set("user_id", userID)
		c.Next()
	})
	g.Use(UserRateLimit(1, 1))
	g.GET("/ping", func(c *gin.Context) { c.Status(http.StatusOK) })

	do := func() int {
		w := httptest.NewRecorder()
		g.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/ping", nil))
		return w.Code
	}

	if code := do(); code != http.StatusOK {
		t.Fatalf("first request: got %d, want 200", code)
	}
	if code := do(); code != http.StatusTooManyRequests {
		t.Fatalf("second request: got %d, want 429", code)
	}
}

// Корзину задаёт limitKeyCtx, а не user_id: лимитер не знает ни одного способа входа.
func TestUserRateLimit_BucketComesFromLimitKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	userID := uuid.New()
	g := gin.New()
	g.Use(func(c *gin.Context) {
		c.Set("user_id", userID)
		c.Set(limitKeyCtx, c.Query("key"))
		c.Next()
	})
	g.Use(UserRateLimit(1, 1))
	g.GET("/ping", func(c *gin.Context) { c.Status(http.StatusOK) })

	do := func(key string) int {
		w := httptest.NewRecorder()
		g.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/ping?key="+key, nil))
		return w.Code
	}

	// burst=1: аккаунт один, но каждый ключ укладывается в свою корзину.
	for _, key := range []string{"a", "b", "c"} {
		if code := do(key); code != http.StatusOK {
			t.Fatalf("key %s: got %d, want 200", key, code)
		}
	}
	if code := do("a"); code != http.StatusTooManyRequests {
		t.Fatalf("repeat in the same bucket: got %d, want 429", code)
	}
}

func TestUserRateLimit_PassesThroughWithoutUserID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	g := gin.New()
	g.Use(UserRateLimit(0, 0)) // rps/burst=0 — заблокировал бы любой реальный ключ
	g.GET("/ping", func(c *gin.Context) { c.Status(http.StatusOK) })

	w := httptest.NewRecorder()
	g.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/ping", nil))

	if w.Code != http.StatusOK {
		t.Fatalf("got %d, want 200 (нет user_id => лимит не применяется)", w.Code)
	}
}

func TestKeyedLimiter_EvictsIdleKeys(t *testing.T) {
	kl := newKeyedLimiter(1, 1)
	now := time.Now()
	kl.now = func() time.Time { return now }

	kl.allow("idle")
	now = now.Add(kl.ttl + time.Second)
	kl.allow("fresh") // новый ключ запускает вычистку

	if _, ok := kl.limiters.Load("idle"); ok {
		t.Fatal("idle key must be evicted after ttl")
	}
	if _, ok := kl.limiters.Load("fresh"); !ok {
		t.Fatal("active key must stay")
	}
	if !kl.allow("idle") {
		t.Fatal("evicted key starts with a full bucket")
	}
}

func TestRateLimit_429CarriesRetryAfter(t *testing.T) {
	gin.SetMode(gin.TestMode)
	g := gin.New()
	g.Use(IPRateLimit(1, 1))
	g.GET("/ping", func(c *gin.Context) { c.Status(http.StatusOK) })

	var w *httptest.ResponseRecorder
	for i := 0; i < 2; i++ {
		w = httptest.NewRecorder()
		g.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/ping", nil))
	}

	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "1" {
		t.Fatalf("got %d, Retry-After=%q; want 429 and 1", w.Code, w.Header().Get("Retry-After"))
	}
}

// Токен раз в 5 с — обещать клиенту секунду нельзя.
func TestKeyedLimiter_RetryAfterRoundsUpSlowRates(t *testing.T) {
	if got := newKeyedLimiter(0.2, 1).retryAfter; got != "5" {
		t.Fatalf("retryAfter = %q, want 5", got)
	}
}
