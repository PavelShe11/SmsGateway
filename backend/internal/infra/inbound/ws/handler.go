package ws

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/config"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"go.uber.org/zap"
)

const (
	pingInterval = 25 * time.Second
	pongWait     = 35 * time.Second
)

type DeviceService interface {
	FindByToken(ctx context.Context, token string) (*entity.Device, error)
	UpdateHeartbeat(ctx context.Context, deviceID uuid.UUID, battery int32, isCharging bool, simList []entity.SimInfo, agentVersion, androidVersion *string) error
	SetOnline(ctx context.Context, deviceID uuid.UUID, isOnline bool) error
}

type SmsDispatcher interface {
	DispatchNextSmsForDevice(ctx context.Context, device *entity.Device)
}

type wsMessage struct {
	Event string          `json:"event"`
	Data  json.RawMessage `json:"data"`
}

type Handler struct {
	deviceSvc DeviceService
	smsSvc    SmsDispatcher
	hub       *Hub
	log       *zap.Logger
	cfg       *config.Config
	upgrader  websocket.Upgrader
}

func NewHandler(deviceSvc DeviceService, smsSvc SmsDispatcher, hub *Hub, log *zap.Logger, cfg *config.Config) *Handler {
	allowed := make(map[string]struct{}, len(cfg.HTTP.AllowedOrigins))
	for _, o := range cfg.HTTP.AllowedOrigins {
		allowed[o] = struct{}{}
	}
	return &Handler{
		deviceSvc: deviceSvc,
		smsSvc:    smsSvc,
		hub:       hub,
		log:       log.Named("ws-handler"),
		cfg:       cfg,
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool {
				origin := r.Header.Get("Origin")
				if origin == "" {
					return true // не-браузерный клиент (мобильное устройство)
				}
				_, ok := allowed[origin]
				return ok
			},
		},
	}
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
//	@Description	- `server:config` — конфигурация сервера (panel_url, version), отправляется первым при подключении
//	@Description	- `server:device_state` — состояние устройства (is_active), отправляется при подключении и при изменении
//	@Description	- `task:send_sms` — задача на отправку SMS
//	@Description
//	@Description	**Формат сообщений:** `{"event":"<name>","data":{...}}`
//	@Tags			WebSocket
//	@Param			X-Device-Token	header	string	true	"Токен устройства, полученный при подключении"
//	@Success		101				"Switching Protocols — соединение установлено"
//	@Failure		401				"Unauthorized — токен отсутствует или недействителен"
//	@Router			/ws [get]
func (h *Handler) ServeWS(c *gin.Context) {
	token := c.GetHeader("X-Device-Token")
	if token == "" {
		c.Status(http.StatusUnauthorized)
		return
	}

	ctx := c.Request.Context()

	device, err := h.deviceSvc.FindByToken(ctx, token)
	if err != nil || device == nil {
		c.Status(http.StatusUnauthorized)
		return
	}

	conn, err := h.upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		h.log.Warn("ws upgrade failed", zap.Error(err))
		return
	}
	defer conn.Close()

	_ = h.deviceSvc.SetOnline(ctx, device.ID, true)
	h.hub.Register(device.ID, conn, device)
	h.hub.SendConfig(device.ID, h.cfg.HTTP.PanelURL, h.cfg.App.Version)
	h.hub.SendDeviceState(device.ID, device.IsActive)
	h.log.Info("device connected", zap.String("device_id", device.ID.String()))
	h.smsSvc.DispatchNextSmsForDevice(ctx, device)

	go func() {
		ticker := time.NewTicker(pingInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if err := h.hub.SendPing(device.ID); err != nil {
					return
				}
			case <-ctx.Done():
				return
			}
		}
	}()

	defer func() {
		h.hub.Unregister(device.ID)
		_ = h.deviceSvc.SetOnline(ctx, device.ID, false)
	}()

	router := NewRouter(h.log).
		On("device:heartbeat", h.handleHeartbeat)
		
	h.readLoop(ctx, conn, device.ID, router)
	h.log.Info("device disconnected", zap.String("device_id", device.ID.String()))
}

func (h *Handler) readLoop(ctx context.Context, conn *websocket.Conn, deviceID uuid.UUID, router *Router) {
	conn.SetReadDeadline(time.Now().Add(pongWait))
	conn.SetPongHandler(func(string) error {
		conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		_, raw, err := conn.ReadMessage()
		if err != nil {
			return
		}

		var msg wsMessage
		if err := json.Unmarshal(raw, &msg); err != nil {
			h.log.Warn("invalid ws message", zap.Error(err))
			continue
		}

		router.Route(ctx, deviceID, msg)
	}
}

func (h *Handler) handleHeartbeat(ctx context.Context, deviceID uuid.UUID, data json.RawMessage) {
	var req struct {
		Battery        int32            `json:"battery"`
		IsCharging     bool             `json:"is_charging"`
		SimList        []entity.SimInfo `json:"sim_list"`
		AgentVersion   *string          `json:"agent_version"`
		AndroidVersion *string          `json:"android_version"`
	}
	if err := json.Unmarshal(data, &req); err != nil {
		h.log.Warn("invalid heartbeat payload", zap.Error(err))
		return
	}
	if err := h.deviceSvc.UpdateHeartbeat(ctx, deviceID, req.Battery, req.IsCharging, req.SimList, req.AgentVersion, req.AndroidVersion); err != nil {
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
