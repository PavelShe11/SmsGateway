package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// newTestRouter — NewRouter без зависимостей: ip и auth — лимитеры под проверкой, rest
// подставляется во все остальные middleware. Хендлеры nil: тесты проверяют только проводку.
func newTestRouter(ip, auth, rest gin.HandlerFunc) http.Handler {
	gin.SetMode(gin.TestMode)
	pass := func(c *gin.Context) { c.Next() }
	return NewRouter(nil, []string{"172.16.0.0/12"}, pass, ip, auth, rest, rest, rest, rest, rest,
		nil, nil, nil, nil, nil, nil, nil, nil, nil, nil).Handler()
}

func TestRouter_AuthLimitGuardsOnlyUnauthenticatedRoutes(t *testing.T) {
	pass := func(c *gin.Context) { c.Next() }
	limited := func(c *gin.Context) { c.AbortWithStatus(http.StatusTeapot) }
	unauthorized := func(c *gin.Context) { c.AbortWithStatus(http.StatusUnauthorized) }
	h := newTestRouter(pass, limited, unauthorized)

	for path, guarded := range map[string]bool{
		"/auth/send-code":              true,
		"/auth/verify-code":            true,
		"/connect/" + uuid.NewString(): true,
		"/auth/logout":                 false,
		"/sms/send":                    false,
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, nil))
		if got := rec.Code == http.StatusTeapot; got != guarded {
			t.Errorf("%s: auth limit applied = %v, want %v (status %d)", path, got, guarded, rec.Code)
		}
	}
}

func TestRouter_TrustsForwardedForOnlyFromPrivateProxies(t *testing.T) {
	pass := func(c *gin.Context) { c.Next() }
	var clientIP string
	h := newTestRouter(func(c *gin.Context) { clientIP = c.ClientIP(); c.Next() }, pass, pass)

	for remote, want := range map[string]string{
		"172.18.0.5:41000":  "198.51.100.7", // Traefik во внутренней сети Docker — заголовку верим
		"203.0.113.9:41000": "203.0.113.9",  // в обход Traefik — заголовок подделан
	} {
		r := httptest.NewRequest(http.MethodGet, "/health", nil)
		r.RemoteAddr = remote
		r.Header.Set("X-Forwarded-For", "198.51.100.7")
		h.ServeHTTP(httptest.NewRecorder(), r)
		if clientIP != want {
			t.Errorf("from %s: ClientIP = %s, want %s", remote, clientIP, want)
		}
	}
}
