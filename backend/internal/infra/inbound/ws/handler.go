package ws

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/PavelShe11/SmsGateway/backend/internal/config"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"go.uber.org/zap"
)

type DeviceService interface {
	UpdateHeartbeat(ctx context.Context, deviceID uuid.UUID, battery int32, isCharging bool, simList []entity.SimInfo, agentVersion, androidVersion *string) error
	SetOnline(ctx context.Context, deviceID uuid.UUID, isOnline bool) error
}

type SmsDispatcher interface {
	DispatchNextSmsForDevice(ctx context.Context, device *entity.Device)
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
	deviceVal, ok := c.Get("device")
	if !ok {
		c.Status(http.StatusUnauthorized)
		return
	}
	device := deviceVal.(*entity.Device)

	conn, err := h.upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		h.log.Warn("ws upgrade failed", zap.Error(err))
		return
	}
	defer conn.Close()

	router := NewRouter(h.log).On("device:heartbeat", h.handleHeartbeat)

	h.hub.Serve(c.Request.Context(), device, conn, h.cfg.HTTP.PanelURL, h.cfg.App.Version, router,
		func(ctx context.Context, isOnline bool) {
			_ = h.deviceSvc.SetOnline(ctx, device.ID, isOnline)
			if isOnline {
				h.smsSvc.DispatchNextSmsForDevice(ctx, device)
			}
		},
	)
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
