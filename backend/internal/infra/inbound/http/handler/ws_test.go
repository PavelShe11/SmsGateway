package handler

import (
	"context"
	"errors"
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
	"go.uber.org/zap/zaptest/observer"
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
	connectErr   error
	connected    chan struct{}
	disconnected chan uuid.UUID
}

func (f *fakeWsDeviceService) Connect(context.Context, *entity.Device, uuid.UUID, uuid.UUID) error {
	close(f.connected)
	return f.connectErr
}

func (f *fakeWsDeviceService) Disconnect(_ context.Context, _, connID uuid.UUID) (bool, error) {
	f.disconnected <- connID
	return true, nil
}

// Kick (отвязка) убирает соединение из реестра раньше, чем ServeWS узнаёт о закрытии
// сокета. Онлайн всё равно должен быть снят: решает не реестр, а online_conn_id в SQL.
func TestWsHandler_ServeWS_DisconnectsAfterKick(t *testing.T) {
	gin.SetMode(gin.TestMode)
	userID, deviceID := uuid.New(), uuid.New()
	svc := &fakeWsDeviceService{connected: make(chan struct{}), disconnected: make(chan uuid.UUID, 1)}
	core, logs := observer.New(zap.InfoLevel)
	log := zap.New(core)
	ctrl := controller.NewWs(log)
	h := NewWsHandler(svc, ctrl, &config.Config{}, log)

	r := gin.New()
	finished := make(chan struct{})
	r.GET("/ws", func(c *gin.Context) {
		defer close(finished)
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
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("handler did not finish")
	}
	opened := logs.FilterMessage("ws opened").All()
	if len(opened) != 1 {
		t.Fatalf("expected one opening log, got %d", len(opened))
	}
	connID := opened[0].ContextMap()["conn_id"]
	if connID == nil || connID == "" {
		t.Fatal("opening log has no conn_id")
	}
	for _, message := range []string{"ws opened", "ws forced close", "ws read closed", "ws closed"} {
		entries := logs.FilterMessage(message).All()
		if len(entries) != 1 {
			t.Fatalf("expected one %q log, got %d", message, len(entries))
		}
		fields := entries[0].ContextMap()
		if fields["device_id"] != deviceID.String() || fields["conn_id"] != connID {
			t.Fatalf("%q has incorrect connection identity: %v", message, fields)
		}
	}
	read := logs.FilterMessage("ws read closed").All()[0].ContextMap()
	if read["error"] == nil || read["pong_received"] != false {
		t.Fatalf("missing read error or incorrect pong state: %v", read)
	}
	if logs.FilterMessage("ws forced close").All()[0].ContextMap()["reason"] != "kick" {
		t.Fatal("forced close log has no kick reason")
	}
	if logs.FilterMessage("ws closed").All()[0].ContextMap()["duration"] == nil {
		t.Fatal("closing log has no duration")
	}
}

func TestWsHandler_ServeWS_CleansUpConnectFailure(t *testing.T) {
	gin.SetMode(gin.TestMode)
	user, device := uuid.New(), uuid.New()
	svc := &fakeWsDeviceService{connected: make(chan struct{}), disconnected: make(chan uuid.UUID, 1), connectErr: errors.New("database")}
	ctrl := controller.NewWs(zap.NewNop())
	h := NewWsHandler(svc, ctrl, &config.Config{}, zap.NewNop())
	r := gin.New()
	r.GET("/ws", func(c *gin.Context) {
		c.Set("device", &entity.Device{ID: device, UserID: &user})
		c.Set("device_session", &entity.DeviceSession{UserID: user})
		h.ServeWS(c)
	})
	srv := httptest.NewServer(r)
	defer srv.Close()
	client, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	select {
	case <-svc.disconnected:
	case <-time.After(2 * time.Second):
		t.Fatal("Connect failure skipped cleanup")
	}
	if _, ok := ctrl.Get(device); ok {
		t.Fatal("failed connection remains registered")
	}
}
