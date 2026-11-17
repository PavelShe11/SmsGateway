package sender

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common/controller"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

func TestMarshalEvent_WrapsEventAndData(t *testing.T) {
	raw, err := marshalEvent("server:config", map[string]any{"version": "1.0.0"})
	if err != nil {
		t.Fatalf("marshalEvent failed: %v", err)
	}

	var msg controller.Message
	if err := json.Unmarshal(raw, &msg); err != nil {
		t.Fatalf("unmarshal envelope failed: %v", err)
	}
	if msg.Event != "server:config" {
		t.Fatalf("expected event %q, got %q", "server:config", msg.Event)
	}

	var data map[string]string
	if err := json.Unmarshal(msg.Data, &data); err != nil {
		t.Fatalf("unmarshal data failed: %v", err)
	}
	if data["version"] != "1.0.0" {
		t.Fatalf("expected version 1.0.0, got %q", data["version"])
	}
}

func TestWs_SendSmsTask_DeviceNotConnected_ReturnsError(t *testing.T) {
	s := NewWs(controller.NewWs(zap.NewNop()), zap.NewNop())

	if err := s.SendSmsTask(context.Background(), uuid.New(), uuid.New(), &entity.Sms{ID: uuid.New()}); err == nil {
		t.Fatal("expected error for a device with no registered connection")
	}
}

func TestWs_SendReconnectCommand_DeviceNotConnected_ReturnsFalse(t *testing.T) {
	s := NewWs(controller.NewWs(zap.NewNop()), zap.NewNop())

	if s.SendReconnectCommand(uuid.New()) {
		t.Fatal("expected false for a device with no registered connection")
	}
}

// Имя события — контракт с агентом (GatewayWsHandler.buildRouter), и компилятор
// его не проверяет: разъехавшись, стороны молча перестанут понимать друг друга.
func TestMarshalEvent_ReconnectCommandName(t *testing.T) {
	raw, err := marshalEvent("command:reconnect", nil)
	if err != nil {
		t.Fatalf("marshalEvent failed: %v", err)
	}
	var msg controller.Message
	if err := json.Unmarshal(raw, &msg); err != nil {
		t.Fatalf("unmarshal envelope failed: %v", err)
	}
	if msg.Event != "command:reconnect" {
		t.Fatalf("expected event %q, got %q", "command:reconnect", msg.Event)
	}
}
