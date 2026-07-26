package ws

import (
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"go.uber.org/zap"
)

func TestHub_unregisterIfCurrent_SameConn_Removes(t *testing.T) {
	h := NewHub(zap.NewNop())
	deviceID := uuid.New()
	var conn websocket.Conn

	h.Register(deviceID, &conn, &entity.Device{ID: deviceID}, "http://panel.local", "1.0.0")

	removed := h.unregisterIfCurrent(deviceID, &conn)

	if !removed {
		t.Fatal("expected unregisterIfCurrent to remove the matching connection")
	}
	if devices := h.ConnectedDevicesForUser(uuid.Nil); len(devices) != 0 {
		t.Fatalf("expected no connected devices after removal, got %d", len(devices))
	}
}

func TestHub_unregisterIfCurrent_StaleConn_DoesNotRemoveNewer(t *testing.T) {
	h := NewHub(zap.NewNop())
	deviceID := uuid.New()
	userID := uuid.New()
	var oldConn, newConn websocket.Conn

	h.Register(deviceID, &oldConn, &entity.Device{ID: deviceID, UserID: userID}, "http://panel.local", "1.0.0")
	h.Register(deviceID, &newConn, &entity.Device{ID: deviceID, UserID: userID}, "http://panel.local", "1.0.0")

	removed := h.unregisterIfCurrent(deviceID, &oldConn)

	if removed {
		t.Fatal("stale connection must not report removal")
	}
	devices := h.ConnectedDevicesForUser(userID)
	if len(devices) != 1 {
		t.Fatalf("expected the newer registration to survive, got %d devices", len(devices))
	}
}
