package handler

import (
	"context"
	"errors"
	"github.com/PavelShe11/SmsGateway/backend/utils/logger"
	"net/http"
	"net/url"
	"strconv"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common"
	"github.com/PavelShe11/SmsGateway/backend/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type DeviceServiceInterface interface {
	ListDevices(ctx context.Context, userID uuid.UUID) ([]*entity.Device, error)
	ListDevicesPage(ctx context.Context, userID uuid.UUID, status, search string, page, pageSize int32) (service.DevicePage, error)
	GetByID(ctx context.Context, id, userID uuid.UUID) (*entity.Device, error)
	// EditDevice возвращает признак того, что изменение требует прохода диспетчеризации
	// (триггеры 4 и 5, §5) — решение принимает сервис, хендлер только исполняет.
	EditDevice(ctx context.Context, id, userID uuid.UUID, isActive *bool, defaultSimID *string, name *string, queueCapacity *int32, balancerWeight *int32) (bool, error)
	UnbindDevice(ctx context.Context, id, userID uuid.UUID) error
	CreateBindingSession(ctx context.Context, userID uuid.UUID) (*entity.DeviceBindingSession, error)
	GetBindingStatus(ctx context.Context, userID, sessionID uuid.UUID) (*entity.DeviceBindingSession, error)
	BindDeviceByID(ctx context.Context, bindingID uuid.UUID, name, androidID string) (*entity.Device, string, []uuid.UUID, error)
}

// DeviceSmsDispatcher — интерфейс, нужный хендлеру, чтобы запустить полный проход по
// парку после реактивации устройства или роста его ёмкости (триггеры 4 и 5,
// docs/sms-dispatch-design.md §5). Здесь только вызов: РЕШАЕТ, нужен ли проход,
// DeviceService.EditDevice. Координация двух сервисов остаётся на этом этаже, потому что
// сервисы одного слоя не зависят друг от друга.
type DeviceSmsDispatcher interface {
	DispatchForUser(ctx context.Context, userID uuid.UUID)
}

type DevicesHandler struct {
	svc     DeviceServiceInterface
	signals service.SignalPublisher
	smsSvc  DeviceSmsDispatcher
	apiURL  string
	log     *zap.Logger
}

func NewDevicesHandler(
	svc DeviceServiceInterface,
	signals service.SignalPublisher,
	smsSvc DeviceSmsDispatcher,
	apiURL string,
	log *zap.Logger,
) *DevicesHandler {
	return &DevicesHandler{
		svc:     svc,
		signals: signals,
		smsSvc:  smsSvc,
		apiURL:  apiURL,
		log:     log.Named("devices-handler"),
	}
}

// ── Request / Response structs ────────────────────────────────────────

// editDeviceRequest.DefaultSimID: поле отсутствует — не менять; "" — сбросить в авто;
// непустая строка — id конкретной SIM из sim_list ответа GET /devices.
type editDeviceRequest struct {
	IsActive      *bool   `json:"is_active"`
	DefaultSimID  *string `json:"default_sim_id"`
	Name          *string `json:"name"`
	QueueCapacity *int32  `json:"queue_capacity"`
	// BalancerWeight — настройка сервера для распределения SMS между устройствами (§4
	// docs/sms-dispatch-design.md); до мобильного приложения не доходит.
	BalancerWeight *int32 `json:"balancer_weight"`
}

type connectLinkResponse struct {
	ConnectURL string `json:"connect_url"`
	ExpiresAt  int64  `json:"expires_at"`
	SessionID  string `json:"session_id"`
}

type connectLinkStatusResponse struct {
	Status   string  `json:"status" enums:"pending,bound"`
	DeviceID *string `json:"device_id,omitempty"`
}

type simResponse struct {
	ID          string  `json:"id"`
	Slot        int     `json:"slot"`
	Operator    string  `json:"operator"`
	CarrierID   *int32  `json:"carrier_id,omitempty"`
	PhoneNumber *string `json:"phone_number,omitempty"`
}

type deviceResponse struct {
	Status     entity.DeviceStatus `json:"status" enums:"syncing,ready"`
	DeviceID   string              `json:"device_id"`
	ShortID    string              `json:"short_id"`
	Name       string              `json:"name"`
	IsOnline   bool                `json:"is_online"`
	IsActive   bool                `json:"is_active"`
	Battery    int32               `json:"battery"`
	IsCharging bool                `json:"is_charging"`
	// Queue — уже назначено гейтом этому телефону, всегда ≤ QueueCapacity (§2 sms-dispatch-design.md).
	Queue int32 `json:"queue"`
	// Backlog — адресовано этому телефону, но гейт ещё не выдал место (ждёт, пока Queue освободится).
	Backlog          int32         `json:"backlog"`
	QueueCapacity    int32         `json:"queue_capacity"`
	BalancerWeight   int32         `json:"balancer_weight"`
	LastOnlineDate   *int64        `json:"last_online_date"`
	DefaultSimID     *string       `json:"default_sim_id"`
	SimList          []simResponse `json:"sim_list"`
	AgentVersion     *string       `json:"agent_version"`
	AndroidVersion   *string       `json:"android_version"`
	AndroidID        *string       `json:"android_id"`
	OnlineInstanceID *string       `json:"online_instance_id"`
}

func deviceToResponse(d *entity.Device) deviceResponse {
	sims := make([]simResponse, 0, len(d.SimList))
	for _, s := range d.SimList {
		sims = append(sims, simResponse{
			ID:          s.ID,
			Slot:        s.Slot,
			Operator:    s.Operator,
			CarrierID:   s.CarrierID,
			PhoneNumber: s.PhoneNumber,
		})
	}

	var defaultSimID *string
	if d.DefaultSimID != nil {
		s := d.DefaultSimID.String()
		defaultSimID = &s
	}

	resp := deviceResponse{
		Status:           d.Status,
		DeviceID:         d.ID.String(),
		ShortID:          d.ShortID,
		Name:             d.Name,
		IsOnline:         d.IsOnline,
		IsActive:         d.IsActive,
		Battery:          d.Battery,
		IsCharging:       d.IsCharging,
		Queue:            d.Queue,
		Backlog:          d.Backlog,
		QueueCapacity:    d.QueueCapacity,
		BalancerWeight:   d.BalancerWeight,
		DefaultSimID:     defaultSimID,
		SimList:          sims,
		AgentVersion:     d.AgentVersion,
		AndroidVersion:   d.AndroidVersion,
		AndroidID:        d.AndroidID,
		OnlineInstanceID: d.OnlineInstanceID,
	}
	if d.LastOnlineAt != nil {
		ts := d.LastOnlineAt.Unix()
		resp.LastOnlineDate = &ts
	}
	return resp
}

// ── Handlers ──────────────────────────────────────────────────────────

// CreateConnectLink godoc
//
//	@Summary	Создание ссылки для подключения устройства
//	@Tags		devices
//	@Produce	json
//	@Success	200	{object}	connectLinkResponse
//	@Failure	401	{object}	common.ErrorResponse
//	@Failure	500	{object}	common.ErrorResponse
//	@Security	sessionAuth
//	@Router		/devices/connect-link [post]
func (h *DevicesHandler) CreateConnectLink(c *gin.Context) {
	userIDVal, ok := c.Get("user_id")
	if !ok {
		common.RespondUnauthorized(c)
		return
	}
	userID := userIDVal.(uuid.UUID)

	bc, err := h.svc.CreateBindingSession(c.Request.Context(), userID)
	if err != nil {
		logger.Ctx(c.Request.Context(), h.log).Error("generate binding code failed", zap.Error(err))
		common.RespondUnexpectedError(c, err)
		return
	}

	connectURL, _ := url.JoinPath(h.apiURL, "connect", bc.ID.String())

	c.JSON(http.StatusOK, connectLinkResponse{
		ConnectURL: connectURL,
		ExpiresAt:  bc.ExpiresAt.Unix(),
		SessionID:  bc.ID.String(),
	})
}

// GetConnectLinkStatus godoc
//
//	@Summary		Статус сессии привязки устройства
//	@Description	Диалог привязки сверяется с ним после обрыва SSE: событие `bound:<session_id>` могло не дойти.
//	@Tags			devices
//	@Produce		json
//	@Param			session_id	path		string	true	"session_id из ответа connect-link"
//	@Success		200			{object}	connectLinkStatusResponse
//	@Failure		401			{object}	common.ErrorResponse
//	@Failure		404			{object}	common.ErrorResponse
//	@Security		sessionAuth
//	@Router			/devices/connect-link/{session_id} [get]
func (h *DevicesHandler) GetConnectLinkStatus(c *gin.Context) {
	userIDVal, ok := c.Get("user_id")
	if !ok {
		common.RespondUnauthorized(c)
		return
	}
	sessionID, err := uuid.Parse(c.Param("session_id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}

	session, err := h.svc.GetBindingStatus(c.Request.Context(), userIDVal.(uuid.UUID), sessionID)
	if err != nil {
		if errors.Is(err, apperr.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
			return
		}
		common.RespondUnexpectedError(c, err)
		return
	}

	resp := connectLinkStatusResponse{Status: "pending"}
	if session.BoundDeviceID != nil {
		id := session.BoundDeviceID.String()
		resp.Status = "bound"
		resp.DeviceID = &id
	}
	c.JSON(http.StatusOK, resp)
}

type deviceCountsResponse struct {
	All      int32 `json:"all"`
	Online   int32 `json:"online"`
	Offline  int32 `json:"offline"`
	Active   int32 `json:"active"`
	Inactive int32 `json:"inactive"`
}

// devicesPageResponse — страница таблицы устройств панели.
type devicesPageResponse struct {
	List       []deviceResponse     `json:"list"`
	Pagination paginationResponse   `json:"pagination"`
	Counts     deviceCountsResponse `json:"counts"`
}

var deviceTabs = map[string]bool{"all": true, "online": true, "offline": true, "active": true, "inactive": true}

// GetAllDevices godoc
//
//	@Summary		Список устройств
//	@Description	Без page_size — все устройства массивом deviceResponse, как раньше. С page_size — объект: страница (online сверху, внутри новые выше) и counts — счётчики вкладок с тем же поиском.
//	@Tags			devices
//	@Produce		json
//	@Param			page		query		int		false	"Номер страницы с 1, только вместе с page_size"
//	@Param			page_size	query		int		false	"Размер страницы, 1–100"
//	@Param			status		query		string	false	"Вкладка: all, online, offline, active, inactive"
//	@Param			search		query		string	false	"Подстрока имени или short id"
//	@Success		200			{object}	devicesPageResponse	"с page_size; без него — массив deviceResponse"
//	@Failure		400			{object}	common.ErrorResponse
//	@Failure		401			{object}	common.ErrorResponse
//	@Failure		500			{object}	common.ErrorResponse
//	@Security		sessionAuth
//	@Security		apiKeyAuth
//	@Router			/devices [get]
func (h *DevicesHandler) GetAllDevices(c *gin.Context) {
	userIDVal, ok := c.Get("user_id")
	if !ok {
		common.RespondUnauthorized(c)
		return
	}
	userID := userIDVal.(uuid.UUID)

	if c.Query("page_size") != "" {
		h.devicesPage(c, userID)
		return
	}

	devices, err := h.svc.ListDevices(c.Request.Context(), userID)
	if err != nil {
		logger.Ctx(c.Request.Context(), h.log).Error("list devices failed", zap.Error(err))
		common.RespondUnexpectedError(c, err)
		return
	}

	resp := make([]deviceResponse, 0, len(devices))
	for _, d := range devices {
		resp = append(resp, deviceToResponse(d))
	}
	c.JSON(http.StatusOK, resp)
}

// devicesPage — ветка GetAllDevices с page_size: страница таблицы панели.
func (h *DevicesHandler) devicesPage(c *gin.Context, userID uuid.UUID) {
	page, errPage := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, errSize := strconv.Atoi(c.Query("page_size"))
	status := c.DefaultQuery("status", "all")
	if errPage != nil || errSize != nil || page < 1 || pageSize < 1 || pageSize > 100 || !deviceTabs[status] {
		common.RespondInvalidRequest(c, "page >= 1, page_size 1..100, status: all|online|offline|active|inactive")
		return
	}

	res, err := h.svc.ListDevicesPage(c.Request.Context(), userID, status, c.Query("search"), int32(page), int32(pageSize))
	if err != nil {
		logger.Ctx(c.Request.Context(), h.log).Error("list devices page failed", zap.Error(err))
		common.RespondUnexpectedError(c, err)
		return
	}

	list := make([]deviceResponse, 0, len(res.Devices))
	for _, d := range res.Devices {
		list = append(list, deviceToResponse(d))
	}
	ct := res.Counts
	c.JSON(http.StatusOK, devicesPageResponse{
		List:       list,
		Pagination: paginationResponse{Page: int32(page), PageSize: int32(pageSize)},
		Counts:     deviceCountsResponse{All: ct.All, Online: ct.Online, Offline: ct.Offline, Active: ct.Active, Inactive: ct.Inactive},
	})
}

// GetDevice godoc
//
//	@Summary	Информация об устройстве
//	@Tags		devices
//	@Produce	json
//	@Param		device_id	path		string	true	"UUID устройства"
//	@Success	200			{object}	deviceResponse
//	@Failure	400			{object}	common.ErrorResponse
//	@Failure	401			{object}	common.ErrorResponse
//	@Failure	404			{object}	common.ErrorResponse
//	@Failure	500			{object}	common.ErrorResponse
//	@Security	sessionAuth
//	@Security	apiKeyAuth
//	@Router		/devices/{device_id} [get]
func (h *DevicesHandler) GetDevice(c *gin.Context) {
	id := c.MustGet("device_id").(uuid.UUID)

	userIDVal, ok := c.Get("user_id")
	if !ok {
		common.RespondUnauthorized(c)
		return
	}
	userID := userIDVal.(uuid.UUID)

	device, err := h.svc.GetByID(c.Request.Context(), id, userID)
	if err != nil {
		if errors.Is(err, apperr.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "device not found"})
			return
		}
		logger.Ctx(c.Request.Context(), h.log).Error("get device failed", zap.String("id", id.String()), zap.Error(err))
		common.RespondUnexpectedError(c, err)
		return
	}

	c.JSON(http.StatusOK, deviceToResponse(device))
}

// EditDevice godoc
//
//	@Summary	Изменить настройки устройства
//	@Tags		devices
//	@Accept		json
//	@Param		device_id	path	string				true	"UUID устройства"
//	@Param		request		body	editDeviceRequest	true	"Настройки"
//	@Success	204
//	@Failure	400	{object}	common.ErrorResponse
//	@Failure	401	{object}	common.ErrorResponse
//	@Failure	500	{object}	common.ErrorResponse
//	@Security	sessionAuth
//	@Security	apiKeyAuth
//	@Router		/devices/{device_id} [patch]
func (h *DevicesHandler) EditDevice(c *gin.Context) {
	id := c.MustGet("device_id").(uuid.UUID)

	var req editDeviceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.RespondInvalidRequest(c, err.Error())
		return
	}

	userIDVal, ok := c.Get("user_id")
	if !ok {
		common.RespondUnauthorized(c)
		return
	}
	userID := userIDVal.(uuid.UUID)

	dispatchNeeded, err := h.svc.EditDevice(c.Request.Context(), id, userID, req.IsActive, req.DefaultSimID, req.Name, req.QueueCapacity, req.BalancerWeight)
	if err != nil {
		if errors.Is(err, apperr.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "device not found"})
			return
		}
		if errors.Is(err, apperr.ErrInvalidSimID) {
			common.RespondInvalidRequest(c, "invalid default_sim_id format")
			return
		}
		if errors.Is(err, apperr.ErrInvalidQueueCapacity) {
			common.RespondInvalidRequest(c, err.Error())
			return
		}
		if errors.Is(err, apperr.ErrInvalidBalancerWeight) {
			common.RespondInvalidRequest(c, err.Error())
			return
		}
		logger.Ctx(c.Request.Context(), h.log).Error("edit device failed", zap.String("id", id.String()), zap.Error(err))
		common.RespondUnexpectedError(c, err)
		return
	}

	// Триггеры 4 и 5 (§5). Что считать поводом для прохода — решил DeviceService; здесь
	// остаётся только позвать SmsService, потому что сервисы одного слоя не зависят друг
	// от друга и координировать их — дело этого этажа.
	if dispatchNeeded {
		h.smsSvc.DispatchForUser(c.Request.Context(), userID)
	}

	c.Status(http.StatusNoContent)
}

// UnbindDevice godoc
//
//	@Summary	Отвязать устройство
//	@Tags		devices
//	@Param		device_id	path	string	true	"UUID устройства"
//	@Success	204
//	@Failure	400	{object}	common.ErrorResponse
//	@Failure	401	{object}	common.ErrorResponse
//	@Failure	500	{object}	common.ErrorResponse
//	@Security	sessionAuth
//	@Security	apiKeyAuth
//	@Security	deviceToken
//	@Router		/devices/{device_id}/unbind [post]
func (h *DevicesHandler) UnbindDevice(c *gin.Context) {
	id := c.MustGet("device_id").(uuid.UUID)

	// WHY: middleware.DeviceTokenAuth уже кладёт "user_id" = фиксированный владелец сессии
	// (не текущий, возможно nil владелец устройства) — единый резолвинг для обоих путей
	// (device-auth и user-auth), см. docs/plans/2026-07-23-device-unbind-sessions.md Task 3/6.
	userIDVal, ok := c.Get("user_id")
	if !ok {
		common.RespondUnauthorized(c)
		return
	}
	userID := userIDVal.(uuid.UUID)

	if err := h.svc.UnbindDevice(c.Request.Context(), id, userID); err != nil {
		logger.Ctx(c.Request.Context(), h.log).Error("unbind device failed", zap.String("id", id.String()), zap.Error(err))
		common.RespondUnexpectedError(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}

// ReconnectDevice godoc
//
//	@Summary	Переподключить агент на устройстве
//	@Tags		devices
//	@Param		device_id	path	string	true	"UUID устройства"
//	@Success	204
//	@Failure	400	{object}	common.ErrorResponse
//	@Failure	401	{object}	common.ErrorResponse
//	@Failure	404	{object}	common.ErrorResponse
//	@Failure	409	{object}	common.ErrorResponse
//	@Security	sessionAuth
//	@Router		/devices/{device_id}/reconnect [post]
func (h *DevicesHandler) ReconnectDevice(c *gin.Context) {
	id := c.MustGet("device_id").(uuid.UUID)

	userIDVal, ok := c.Get("user_id")
	if !ok {
		common.RespondUnauthorized(c)
		return
	}
	userID := userIDVal.(uuid.UUID)

	device, err := h.svc.GetByID(c.Request.Context(), id, userID)
	if err != nil {
		if errors.Is(err, apperr.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "device not found"})
			return
		}
		common.RespondUnexpectedError(c, err)
		return
	}

	// Основание для 409 — БД, а не локальный сокет: инстанс, принявший запрос, не
	// обязан владеть соединением устройства, и его собственный conns тут ничего
	// не значит. 204 означает «устройство числится в сети, команда отправлена».
	if !device.IsOnline {
		c.JSON(http.StatusConflict, gin.H{"error": "device is not online"})
		return
	}

	if err := h.signals.Publish(c.Request.Context(), service.SignalReconnect, id); err != nil {
		logger.Ctx(c.Request.Context(), h.log).Error("publish reconnect signal failed", zap.String("id", id.String()), zap.Error(err))
		common.RespondUnexpectedError(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}
