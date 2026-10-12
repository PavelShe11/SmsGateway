package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/config"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common/controller"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"go.uber.org/zap"
)

func TestWsHandler_ServeWS_NoDeviceInContext_Returns401(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &WsHandler{log: zap.NewNop()}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/ws", nil)

	h.ServeWS(c)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

type fakeWsDeviceService struct {
	connected    chan struct{}
	disconnected chan uuid.UUID
}

func (f *fakeWsDeviceService) Connect(context.Context, *entity.Device, uuid.UUID, uuid.UUID) error {
	close(f.connected)
	return nil
}

func (f *fakeWsDeviceService) Disconnect(_ context.Context, _, connID, _ uuid.UUID) (bool, error) {
	f.disconnected <- connID
	return true, nil
}

type noopWsSmsDispatcher struct{}

func (noopWsSmsDispatcher) DispatchForDevice(context.Context, *entity.Device) {}

// Kick (отвязка) убирает соединение из реестра раньше, чем ServeWS узнаёт о закрытии
// сокета. Онлайн всё равно должен быть снят: решает не реестр, а online_conn_id в SQL.
func TestWsHandler_ServeWS_DisconnectsAfterKick(t *testing.T) {
	gin.SetMode(gin.TestMode)
	userID, deviceID := uuid.New(), uuid.New()
	svc := &fakeWsDeviceService{connected: make(chan struct{}), disconnected: make(chan uuid.UUID, 1)}
	ctrl := controller.NewWs(zap.NewNop())
	h := NewWsHandler(svc, noopWsSmsDispatcher{}, ctrl, &config.Config{}, zap.NewNop())

	r := gin.New()
	r.GET("/ws", func(c *gin.Context) {
		c.Set("device", &entity.Device{ID: deviceID, UserID: &userID})
		c.Set("device_session", &entity.DeviceSession{DeviceID: deviceID, UserID: userID})
		h.ServeWS(c)
	})
	srv := httptest.NewServer(r)
	defer srv.Close()

	client, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/ws", nil)
	if err != nil {
		t.Fatalf("dial failed: %v", err)
	}
	defer client.Close()

	select {
	case <-svc.connected:
	case <-time.After(2 * time.Second):
		t.Fatal("device was not connected")
	}

	ctrl.Kick(deviceID)

	select {
	case <-svc.disconnected:
	case <-time.After(2 * time.Second):
		t.Fatal("online must be cleared after kick, but DeviceService.Disconnect was not called")
	}
}
