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

// SmsService — минимальный интерфейс нужный WS-хендлеру.
type SmsService interface {
	FindPendingForDevice(ctx context.Context, userID, deviceID uuid.UUID) (*entity.Sms, error)
	UpdateDeviceTook(ctx context.Context, smsID, deviceID uuid.UUID, status entity.SmsStatus) error
	CreateIncoming(ctx context.Context, userID, deviceID uuid.UUID, phone, message string) (*entity.Sms, error)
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
	smsSvc    SmsService
	log       *zap.Logger
}

func NewHandler(deviceSvc DeviceService, smsSvc SmsService, log *zap.Logger) *Handler {
	return &Handler{deviceSvc: deviceSvc, smsSvc: smsSvc, log: log.Named("ws-handler")}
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
			h.sendNextPendingSms(ctx, conn, d)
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
			case "sms:status":
				h.handleSmsStatus(ctx, conn, device, msg.Data)
			case "sms:incoming":
				h.handleSmsIncoming(ctx, device, msg.Data)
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

func (h *Handler) handleSmsStatus(ctx context.Context, conn *websocket.Conn, device *entity.Device, data json.RawMessage) {
	var req struct {
		SmsID  string `json:"sms_id"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(data, &req); err != nil || req.SmsID == "" || req.Status == "" {
		h.log.Warn("invalid sms:status payload", zap.Error(err))
		return
	}

	smsID, err := uuid.Parse(req.SmsID)
	if err != nil {
		h.log.Warn("invalid sms_id in sms:status", zap.String("sms_id", req.SmsID))
		return
	}

	status := entity.SmsStatus(req.Status)
	if err := h.smsSvc.UpdateDeviceTook(ctx, smsID, device.ID, status); err != nil {
		h.log.Error("UpdateDeviceTook failed", zap.Error(err))
	}

	h.log.Info("sms status updated", zap.String("sms_id", req.SmsID), zap.String("status", req.Status))

	// Отправить следующий pending SMS
	h.sendNextPendingSms(ctx, conn, device)
}

func (h *Handler) handleSmsIncoming(ctx context.Context, device *entity.Device, data json.RawMessage) {
	var req struct {
		PhoneNumber string `json:"phone_number"`
		Message     string `json:"message"`
		TimeReceive int64  `json:"time_receive"`
	}
	if err := json.Unmarshal(data, &req); err != nil || req.PhoneNumber == "" || req.Message == "" {
		h.log.Warn("invalid sms:incoming payload", zap.Error(err))
		return
	}

	sms, err := h.smsSvc.CreateIncoming(ctx, device.UserID, device.ID, req.PhoneNumber, req.Message)
	if err != nil {
		h.log.Error("CreateIncoming failed", zap.Error(err))
		return
	}

	h.log.Info("incoming sms saved", zap.String("sms_id", sms.ID.String()), zap.String("phone", req.PhoneNumber))
}

func (h *Handler) sendNextPendingSms(ctx context.Context, conn *websocket.Conn, device *entity.Device) {
	if !device.IsActive {
		return
	}

	sms, err := h.smsSvc.FindPendingForDevice(ctx, device.UserID, device.ID)
	if err != nil {
		// ErrSmsNotFound — очередь пуста, это нормально
		return
	}

	toSim := int32(-2) // дефолтная SIM
	if sms.ToSim != nil {
		toSim = *sms.ToSim
	}

	h.sendEvent(conn, "task:send_sms", map[string]any{
		"sms_id":       sms.ID.String(),
		"message":      sms.Message,
		"phone_number": sms.PhoneNumber,
		"to_sim":       toSim,
	})

	h.log.Info("task:send_sms sent", zap.String("sms_id", sms.ID.String()), zap.String("device_id", device.ID.String()))
}
