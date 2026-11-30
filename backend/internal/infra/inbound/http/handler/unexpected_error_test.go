package handler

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
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// failingListDevices — ListDevices возвращает заданную ошибку, остальное как у fakeDeviceServiceInterface.
type failingListDevices struct {
	fakeDeviceServiceInterface
	err error
}

func (f failingListDevices) ListDevices(context.Context, uuid.UUID) ([]*entity.Device, error) {
	return nil, f.err
}

func TestHandler_UnexpectedErrorStatus(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for name, tc := range map[string]struct {
		err  error
		want int
	}{
		"db unavailable": {fmt.Errorf("%w: failed to connect", apperr.ErrDBUnavailable), http.StatusServiceUnavailable},
		"other":          {errors.New("boom"), http.StatusInternalServerError},
	} {
		t.Run(name, func(t *testing.T) {
			h := NewDevicesHandler(failingListDevices{err: tc.err}, &spyPublisher{}, &fakeSmsDispatcher{}, "", zap.NewNop())
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodGet, "/devices", nil)
			c.Set("user_id", uuid.New())

			h.GetAllDevices(c)

			if w.Code != tc.want {
				t.Fatalf("got %d, want %d", w.Code, tc.want)
			}
		})
	}
}
