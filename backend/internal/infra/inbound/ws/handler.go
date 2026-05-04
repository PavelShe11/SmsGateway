package ws

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"go.uber.org/zap"
)

// DeviceService — минимальный интерфейс нужный WS-хендлеру.
type DeviceService interface {
	FindByToken(ctx context.Context, token string) (*entity.Device, error)
	BindDevice(ctx context.Context, code, name string) (*entity.Device, string, error)
	UpdateHeartbeat(ctx context.Context, deviceID uuid.UUID, battery int32, isCharging bool, simList []entity.SimInfo) error
	SetOnline(ctx context.Context, deviceID uuid.UUID, isOnline bool) error
}

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

// wsMessage — универсальный конверт для WS-сообщений.
type wsMessage struct {
	Event string          `json:"event"`
	Data  json.RawMessage `json:"data"`
}

// Handler обрабатывает WebSocket-соединения от Android-устройств.
type Handler struct {
	deviceSvc DeviceService
	log       *zap.Logger
}

func NewHandler(deviceSvc DeviceService, log *zap.Logger) *Handler {
	return &Handler{deviceSvc: deviceSvc, log: log.Named("ws-handler")}
}

func (h *Handler) ServeWS(c *gin.Context) {
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		h.log.Warn("ws upgrade failed", zap.Error(err))
		return
	}
	defer conn.Close()

	ctx := c.Request.Context()

	var device *entity.Device
	if token := c.Query("token"); token != "" {
		if d, err := h.deviceSvc.FindByToken(ctx, token); err == nil {
			device = d
			_ = h.deviceSvc.SetOnline(ctx, d.ID, true)
			h.log.Info("device connected", zap.String("device_id", d.ID.String()))
		}
	}

	defer func() {
		if device != nil {
			_ = h.deviceSvc.SetOnline(ctx, device.ID, false)
		}
	}()

	for {
		_, raw, err := conn.ReadMessage()
		if err != nil {
			if device != nil {
				h.log.Info("device disconnected", zap.String("device_id", device.ID.String()))
			}
			return
		}

		var msg wsMessage
		if err := json.Unmarshal(raw, &msg); err != nil {
			h.log.Warn("invalid ws message", zap.Error(err))
			continue
		}

		if device == nil && msg.Event == "device:bind" {
			device = h.handleBind(ctx, conn, msg.Data)
		} else {
			switch msg.Event {
			case "device:heartbeat":
				h.handleHeartbeat(ctx, device.ID, msg.Data)
			default:
				h.log.Warn("unknown ws event", zap.String("event", msg.Event))
			}
		}
	}
}

func (h *Handler) handleBind(ctx context.Context, conn *websocket.Conn, data json.RawMessage) *entity.Device {
	var req struct {
		Code string `json:"code"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(data, &req); err != nil || req.Code == "" || req.Name == "" {
		h.sendError(conn, "device:bind_error", "invalid payload")
		return nil
	}

	device, plainToken, err := h.deviceSvc.BindDevice(ctx, req.Code, req.Name)
	if err != nil {
		h.sendError(conn, "device:bind_error", "invalid or expired code")
		return nil
	}

	_ = h.deviceSvc.SetOnline(ctx, device.ID, true)

	h.log.Info("device bound", zap.String("device_id", device.ID.String()), zap.String("name", device.Name))
	h.sendEvent(conn, "device:bind_success", map[string]string{
		"device_token": plainToken,
		"device_id":    device.ID.String(),
	})
	return device
}

func (h *Handler) handleHeartbeat(ctx context.Context, deviceID uuid.UUID, data json.RawMessage) {
	var req struct {
		Battery    int32            `json:"battery"`
		IsCharging bool             `json:"is_charging"`
		SimList    []entity.SimInfo `json:"sim_list"`
	}
	if err := json.Unmarshal(data, &req); err != nil {
		h.log.Warn("invalid heartbeat payload", zap.Error(err))
		return
	}
	if err := h.deviceSvc.UpdateHeartbeat(ctx, deviceID, req.Battery, req.IsCharging, req.SimList); err != nil {
		h.log.Error("update heartbeat failed", zap.Error(err))
	}
}

func (h *Handler) sendEvent(conn *websocket.Conn, event string, data any) {
	payload, _ := json.Marshal(data)
	msg, _ := json.Marshal(wsMessage{Event: event, Data: payload})
	_ = conn.WriteMessage(websocket.TextMessage, msg)
}

func (h *Handler) sendError(conn *websocket.Conn, event, errMsg string) {
	h.sendEvent(conn, event, map[string]string{"error": errMsg})
}
