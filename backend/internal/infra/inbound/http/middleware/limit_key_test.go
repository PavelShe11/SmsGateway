package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// Каждый настоящий способ входа кладёт ключ корзины лимита со своим префиксом и тот же user_id,
// который читают хендлеры.
func TestAuthMiddleware_SetsOwnLimitKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	log := zap.NewNop()
	userID, sessionID, deviceID := uuid.New(), uuid.New(), uuid.New()

	cases := []struct {
		name    string
		mw      gin.HandlerFunc
		prepare func(*http.Request)
		wantKey string
	}{
		{
			name: "api key",
			mw: ApiKeyAuth(apiKeyValidatorFunc(func() (*entity.ApiKey, error) {
				return &entity.ApiKey{UserID: userID}, nil
			}), log),
			prepare: func(r *http.Request) { r.Header.Set("X-Api-Key", "key") },
			wantKey: "apikey:" + userID.String(),
		},
		{
			name: "session",
			mw: SessionAuth(sessionValidatorFunc(func() (*entity.Session, error) {
				return &entity.Session{ID: sessionID, UserID: userID}, nil
			}), log),
			prepare: func(r *http.Request) { r.AddCookie(&http.Cookie{Name: "session", Value: "token"}) },
			wantKey: "session:" + userID.String(),
		},
		{
			name: "device token",
			mw: DeviceTokenAuth(deviceFinderFunc(func() (*entity.Device, *entity.DeviceSession, error) {
				return &entity.Device{ID: deviceID}, &entity.DeviceSession{UserID: userID}, nil
			}), log),
			prepare: func(r *http.Request) { r.Header.Set("X-Device-Token", "token") },
			wantKey: "device:" + deviceID.String(),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotKey string
			var gotUserID any
			r := gin.New()
			r.GET("/", tc.mw, func(c *gin.Context) {
				gotKey = c.GetString(limitKeyCtx)
				gotUserID, _ = c.Get("user_id")
				c.Status(http.StatusOK)
			})
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			tc.prepare(req)
			r.ServeHTTP(httptest.NewRecorder(), req)

			if gotKey != tc.wantKey {
				t.Errorf("limit key = %q, want %q", gotKey, tc.wantKey)
			}
			if gotUserID != userID {
				t.Errorf("user_id = %v, want %v", gotUserID, userID)
			}
		})
	}
}
