package handler

import (
	"context"
	"github.com/PavelShe11/SmsGateway/backend/utils/logger"
	"net/http"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/config"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common/controller"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"go.uber.org/zap"
)

// WsDeviceService — интерфейс, нужный WsHandler для регистрации подключения.
// *service.DeviceService удовлетворяет ему неявно.
type WsDeviceService interface {
	Connect(ctx context.Context, device *entity.Device, userID, connID uuid.UUID) error
	Disconnect(ctx context.Context, deviceID, connID uuid.UUID) (bool, error)
}

// WsSmsDispatcher — интерфейс, нужный WsHandler, чтобы на подключении устройства сначала
// переотправить задачи с проставленным handed_at, а потом поставить задачу на проход по
// парку (триггер 3, docs/sms-dispatch-design.md §5).
type WsSmsDispatcher interface {
	DispatchForDevice(ctx context.Context, device *entity.Device)
}

// WsHandler — чистый HTTP-слой: апгрейд соединения и делегирование остального
// WsController (состояние, ввод-вывод и диспетчеризация событий). WsRouter
// здесь не нужен вообще — он нужен только один раз, при старте DI, чтобы
// зарегистрировать обработчики в WsController.On(...).
type WsHandler struct {
	deviceSvc  WsDeviceService
	smsSvc     WsSmsDispatcher
	controller *controller.Ws
	cfg        *config.Config
	log        *zap.Logger
	upgrader   websocket.Upgrader
}

func NewWsHandler(deviceSvc WsDeviceService, smsSvc WsSmsDispatcher, controller *controller.Ws, cfg *config.Config, log *zap.Logger) *WsHandler {
	allowed := make(map[string]struct{}, len(cfg.HTTP.AllowedOrigins))
	for _, o := range cfg.HTTP.AllowedOrigins {
		allowed[o] = struct{}{}
	}
	return &WsHandler{
		deviceSvc:  deviceSvc,
		smsSvc:     smsSvc,
		controller: controller,
		cfg:        cfg,
		log:        log.Named("ws-handler"),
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
func (h *WsHandler) ServeWS(c *gin.Context) {
	deviceVal, ok := c.Get("device")
	if !ok {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	device := deviceVal.(*entity.Device)

	sessionVal, ok := c.Get("device_session")
	if !ok {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	session := sessionVal.(*entity.DeviceSession)
	// WHY: живой WS разрешён только текущему активному владельцу — отвязанная (draining)
	// сессия может слать только REST PATCH по уже взятым SMS, не переподключаться.
	if device.UserID == nil || *device.UserID != session.UserID {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}

	conn, err := h.upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		logger.Ctx(c.Request.Context(), h.log).Warn("ws upgrade failed", zap.Error(err))
		return
	}
	defer conn.Close()

	// connID — та же роль, что у указателя *websocket.Conn в controller.Disconnect,
	// только выраженная значением, которое видно из другого процесса.
	connID := uuid.New()
	log := logger.Ctx(c.Request.Context(), h.log).With(zap.String("device_id", device.ID.String()), zap.String("conn_id", connID.String()))
	openedAt := time.Now()
	log.Info("ws opened")
	h.controller.Register(device.ID, conn, session.UserID, connID)

	ctx := c.Request.Context()
	if err := h.deviceSvc.Connect(ctx, device, session.UserID, connID); err != nil {
		log.Error("device connect failed", zap.Error(err))
	}
	h.smsSvc.DispatchForDevice(ctx, device)

	h.controller.Serve(ctx, device.ID, conn, connID)
	log.Info("ws closed", zap.Duration("duration", time.Since(openedAt)))

	// Реестр к этому моменту мог опустеть без нас (kick при отвязке, CloseAll при
	// остановке) или уже держать новое соединение этого устройства. На снятие онлайна
	// это не влияет: «моё ли это соединение» решает SQL по online_conn_id.
	h.controller.Disconnect(device.ID, conn)
	// Соединение уже разорвано, и request-контекст к этому моменту может быть
	// отменён — снятие онлайна не должно зависеть от его живости.
	if _, err := h.deviceSvc.Disconnect(context.WithoutCancel(ctx), device.ID, connID); err != nil {
		log.Error("device disconnect failed", zap.Error(err))
	}
}
