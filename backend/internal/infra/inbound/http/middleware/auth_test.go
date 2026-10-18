package middleware

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type apiKeyValidatorFunc func() (*entity.ApiKey, error)

func (f apiKeyValidatorFunc) ValidateApiKey(context.Context, string) (*entity.ApiKey, error) {
	return f()
}

type sessionValidatorFunc func() (*entity.Session, error)

func (f sessionValidatorFunc) ValidateSession(context.Context, string) (*entity.Session, error) {
	return f()
}

type deviceFinderFunc func() (*entity.Device, *entity.DeviceSession, error)

func (f deviceFinderFunc) FindByToken(context.Context, string) (*entity.Device, *entity.DeviceSession, error) {
	return f()
}

// serve прогоняет запрос через middleware и хендлер, который, как настоящие, сам отвечает
// 401 без user_id в контексте. Возвращает код ответа и дошёл ли запрос до хендлера.
func serve(mw gin.HandlerFunc, prepare func(*http.Request)) (int, bool) {
	gin.SetMode(gin.TestMode)
	reached := false
	r := gin.New()
	r.GET("/", mw, func(c *gin.Context) {
		reached = true
		if _, ok := c.Get("user_id"); !ok {
			c.Status(http.StatusUnauthorized)
			return
		}
		c.Status(http.StatusOK)
	})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	prepare(req)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w.Code, reached
}

func TestAuthMiddleware_CheckOutcomes(t *testing.T) {
	log := zap.NewNop()
	dbDown := fmt.Errorf("%w: failed to connect", apperr.ErrDBUnavailable)
	boom := errors.New("boom")

	type outcome struct {
		code    int
		reached bool
	}
	rejected := outcome{http.StatusUnauthorized, true}
	unavailable := outcome{http.StatusServiceUnavailable, false}
	internal := outcome{http.StatusInternalServerError, false}

	withApiKey := func(r *http.Request) { r.Header.Set("X-Api-Key", "key") }
	withSession := func(r *http.Request) { r.AddCookie(&http.Cookie{Name: "session", Value: "token"}) }
	withDevice := func(r *http.Request) { r.Header.Set("X-Device-Token", "token") }

	apiKey := func(err error) gin.HandlerFunc {
		return ApiKeyAuth(apiKeyValidatorFunc(func() (*entity.ApiKey, error) { return nil, err }), log)
	}
	session := func(err error) gin.HandlerFunc {
		return SessionAuth(sessionValidatorFunc(func() (*entity.Session, error) { return nil, err }), log)
	}
	device := func(err error) gin.HandlerFunc {
		return DeviceTokenAuth(deviceFinderFunc(func() (*entity.Device, *entity.DeviceSession, error) { return nil, nil, err }), log)
	}

	for name, tc := range map[string]struct {
		mw      gin.HandlerFunc
		prepare func(*http.Request)
		want    outcome
	}{
		"api key not found": {apiKey(apperr.ErrNotFound), withApiKey, rejected},
		"api key inactive":  {apiKey(apperr.ErrApiKeyInactive), withApiKey, rejected},
		"api key db down":   {apiKey(dbDown), withApiKey, unavailable},
		"api key other":     {apiKey(boom), withApiKey, internal},
		"session expired":   {session(apperr.ErrSessionExpired), withSession, rejected},
		"session db down":   {session(dbDown), withSession, unavailable},
		"session other":     {session(boom), withSession, internal},
		"device not found":  {device(apperr.ErrNotFound), withDevice, rejected},
		"device db down":    {device(dbDown), withDevice, unavailable},
		"device other":      {device(boom), withDevice, internal},
	} {
		t.Run(name, func(t *testing.T) {
			code, reached := serve(tc.mw, tc.prepare)
			if got := (outcome{code, reached}); got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}
