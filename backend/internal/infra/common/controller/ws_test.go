package controller

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"go.uber.org/zap"
)

func TestWsController_UnregisterIfCurrent_SameConn_Removes(t *testing.T) {
	c := NewWs(zap.NewNop())
	deviceID := uuid.New()
	var conn websocket.Conn

	c.Register(deviceID, &conn, &entity.Device{ID: deviceID})

	removed := c.UnregisterIfCurrent(deviceID, &conn)

	if !removed {
		t.Fatal("expected UnregisterIfCurrent to remove the matching connection")
	}
	if _, ok := c.Get(deviceID); ok {
		t.Fatal("expected no connection after removal")
	}
}

func TestWsController_UnregisterIfCurrent_StaleConn_DoesNotRemoveNewer(t *testing.T) {
	c := NewWs(zap.NewNop())
	deviceID := uuid.New()
	userID := uuid.New()
	var oldConn, newConn websocket.Conn

	c.Register(deviceID, &oldConn, &entity.Device{ID: deviceID, UserID: userID})
	c.Register(deviceID, &newConn, &entity.Device{ID: deviceID, UserID: userID})

	removed := c.UnregisterIfCurrent(deviceID, &oldConn)

	if removed {
		t.Fatal("stale connection must not report removal")
	}
	devices := c.ConnectedDevicesForUser(userID)
	if len(devices) != 1 {
		t.Fatalf("expected the newer registration to survive, got %d devices", len(devices))
	}
}

func TestWsController_Write_DeviceNotConnected_ReturnsError(t *testing.T) {
	c := NewWs(zap.NewNop())

	if err := c.Write(uuid.New(), []byte(`{}`)); err == nil {
		t.Fatal("expected error writing to a device with no registered connection")
	}
}

func TestWsController_On_RegistersHandler_UsedByDispatch(t *testing.T) {
	c := NewWs(zap.NewNop())
	var called bool
	c.On("test:event", func(ctx context.Context, deviceID uuid.UUID, data json.RawMessage) {
		called = true
	})

	h, ok := c.handlers["test:event"]
	if !ok {
		t.Fatal("expected handler to be registered")
	}
	h(context.Background(), uuid.New(), nil)
	if !called {
		t.Fatal("expected registered handler to be callable")
	}
}
