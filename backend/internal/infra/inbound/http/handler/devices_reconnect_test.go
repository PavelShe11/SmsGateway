package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// spyPublisher — фейк service.SignalPublisher для хендлер-тестов: запоминает, что было
// опубликовано, вместо похода в БД через pg_notify.
type spyPublisher struct {
	published []struct {
		kind     string
		deviceID uuid.UUID
	}
}

func (s *spyPublisher) Publish(_ context.Context, kind string, deviceID uuid.UUID) error {
	s.published = append(s.published, struct {
		kind     string
		deviceID uuid.UUID
	}{kind, deviceID})
	return nil
}

// 409 выносится по БД, а не по локальному сокету: инстанс, принявший запрос, может
// не владеть соединением устройства, и раньше ответ зависел от того, куда попал запрос.
func TestReconnectDevice_OfflineDeviceReturns409(t *testing.T) {
	gin.SetMode(gin.TestMode)
	deviceID, userID := uuid.New(), uuid.New()
	signals := &spyPublisher{}
	h := NewDevicesHandler(
		fakeDeviceServiceInterface{device: &entity.Device{ID: deviceID, IsOnline: false}},
		signals,
		&fakeSmsDispatcher{},
		"",
		zap.NewNop(),
	)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/devices/"+deviceID.String()+"/reconnect", nil)
	c.Set("device_id", deviceID)
	c.Set("user_id", userID)

	h.ReconnectDevice(c)

	if w.Code != http.StatusConflict {
		t.Fatalf("got %d, want 409", w.Code)
	}
	if len(signals.published) != 0 {
		t.Fatalf("offline device must not publish: %+v", signals.published)
	}
}

func TestReconnectDevice_OnlineDevicePublishesReconnect(t *testing.T) {
	gin.SetMode(gin.TestMode)
	deviceID, userID := uuid.New(), uuid.New()
	signals := &spyPublisher{}
	h := NewDevicesHandler(
		fakeDeviceServiceInterface{device: &entity.Device{ID: deviceID, IsOnline: true}},
		signals,
		&fakeSmsDispatcher{},
		"",
		zap.NewNop(),
	)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/devices/"+deviceID.String()+"/reconnect", nil)
	c.Set("device_id", deviceID)
	c.Set("user_id", userID)

	h.ReconnectDevice(c)
	c.Writer.WriteHeaderNow() // flush gin's buffered status (no body write happens on the 204 path)

	if w.Code != http.StatusNoContent {
		t.Fatalf("got %d, want 204", w.Code)
	}
	if len(signals.published) != 1 || signals.published[0].kind != service.SignalReconnect {
		t.Fatalf("got %+v, want one reconnect", signals.published)
	}
}
