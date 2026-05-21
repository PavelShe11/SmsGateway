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

type DeviceService interface {
	FindByToken(ctx context.Context, token string) (*entity.Device, error)
	UpdateHeartbeat(ctx context.Context, deviceID uuid.UUID, battery int32, isCharging bool, simList []entity.SimInfo) error
	SetOnline(ctx context.Context, deviceID uuid.UUID, isOnline bool) error
}

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

type wsMessage struct {
	Event string          `json:"event"`
	Data  json.RawMessage `json:"data"`
}

type Handler struct {
	deviceSvc DeviceService
	hub       *Hub
	log       *zap.Logger
}

func NewHandler(deviceSvc DeviceService, hub *Hub, log *zap.Logger) *Handler {
	return &Handler{deviceSvc: deviceSvc, hub: hub, log: log.Named("ws-handler")}
}

// ServeWS godoc
//
//	@Summary		WebSocket-подключение устройства
//	@Description	Устанавливает постоянное WebSocket-соединение с Android-устройством.
//	@Description	После подключения сервер немедленно отправляет все ожидающие SMS-задачи.
//	@Description
//	@Description	**Входящие события (device → server):**
//	@Description	- `device:heartbeat` — обновление статуса устройства (батарея, SIM-карты)
//	@Description
//	@Description	**Исходящие события (server → device):**
//	@Description	- `task:send_sms` — задача на отправку SMS
//	@Description
//	@Description	**Формат сообщений:** `{"event":"<name>","data":{...}}`
//	@Tags			WebSocket
//	@Param			X-Device-Token	header	string	true	"Токен устройства, полученный при подключении"
//	@Success		101				"Switching Protocols — соединение установлено"
//	@Failure		401				"Unauthorized — токен отсутствует или недействителен"
//	@Router			/ws [get]
func (h *Handler) ServeWS(c *gin.Context) {
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		h.log.Warn("ws upgrade failed", zap.Error(err))
		return
	}
	defer conn.Close()

	ctx := c.Request.Context()

	var device *entity.Device
	if token := c.GetHeader("X-Device-Token"); token != "" {
		if d, err := h.deviceSvc.FindByToken(ctx, token); err == nil {
			device = d
			_ = h.deviceSvc.SetOnline(ctx, d.ID, true)
			h.hub.Register(d.ID, conn, d)
			h.log.Info("device connected", zap.String("device_id", d.ID.String()))
			h.hub.SendNextSms(ctx, d)
		}
	}

	defer func() {
		if device != nil {
			h.hub.Unregister(device.ID)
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

		if device == nil {
			continue
		}

		var msg wsMessage
		if err := json.Unmarshal(raw, &msg); err != nil {
			h.log.Warn("invalid ws message", zap.Error(err))
			continue
		}

		switch msg.Event {
		case "device:heartbeat":
			h.handleHeartbeat(ctx, device.ID, msg.Data)
		default:
			h.log.Warn("unknown ws event", zap.String("event", msg.Event))
		}
	}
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

func marshalEvent(event string, data any) ([]byte, error) {
	payload, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	return json.Marshal(wsMessage{Event: event, Data: payload})
}
