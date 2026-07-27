package handler

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type DeviceServiceInterface interface {
	ListDevices(ctx context.Context, userID uuid.UUID) ([]*entity.Device, error)
	GetByID(ctx context.Context, id, userID uuid.UUID) (*entity.Device, error)
	EditDevice(ctx context.Context, id, userID uuid.UUID, isActive *bool, toSim *int32, smsDelay *int32, name *string) error
	DeleteDevice(ctx context.Context, id, userID uuid.UUID) error
	CreateBindingSession(ctx context.Context, userID uuid.UUID) (*entity.DeviceBindingSession, error)
	BindDeviceByID(ctx context.Context, bindingID uuid.UUID, name, androidID string) (*entity.Device, string, error)
}

// DeviceHubInterface — часть WsHub, нужная HTTP-хендлеру устройств.
type DeviceHubInterface interface {
	Unregister(deviceID uuid.UUID)
}

// DeviceSenderInterface — часть sender.Ws, нужная HTTP-хендлеру устройств.
type DeviceSenderInterface interface {
	SendRestartCommand(deviceID uuid.UUID) bool
	SendDeviceState(deviceID uuid.UUID, isActive bool)
}

type DeviceSmsPusher interface {
	DispatchNextSmsForUser(ctx context.Context, userID uuid.UUID)
}

type DevicesHandler struct {
	svc    DeviceServiceInterface
	hub    DeviceHubInterface
	sender DeviceSenderInterface
	smsSvc DeviceSmsPusher
	apiURL string
	log    *zap.Logger
}

func NewDevicesHandler(svc DeviceServiceInterface, hub DeviceHubInterface, sender DeviceSenderInterface, smsSvc DeviceSmsPusher, apiURL string, log *zap.Logger) *DevicesHandler {
	return &DevicesHandler{svc: svc, hub: hub, sender: sender, smsSvc: smsSvc, apiURL: apiURL, log: log.Named("devices-handler")}
}

// ── Request / Response structs ────────────────────────────────────────

type editDeviceRequest struct {
	IsActive *bool   `json:"is_active"`
	ToSim    *int32  `json:"to_sim"`
	SmsDelay *int32  `json:"sms_delay"`
	Name     *string `json:"name"`
}

type connectLinkResponse struct {
	ConnectURL string `json:"connect_url"`
	ExpiresAt  int64  `json:"expires_at"`
}

type simResponse struct {
	ID             string  `json:"id"`
	Slot           int     `json:"slot"`
	Operator       string  `json:"operator"`
	SubscriptionID *int64  `json:"subscription_id,omitempty"`
	CarrierID      *int32  `json:"carrier_id,omitempty"`
	PhoneNumber    *string `json:"phone_number,omitempty"`
}

type deviceResponse struct {
	DeviceID       string        `json:"device_id"`
	ShortID        string        `json:"short_id"`
	Name           string        `json:"name"`
	IsOnline       bool          `json:"is_online"`
	IsActive       bool          `json:"is_active"`
	Battery        int32         `json:"battery"`
	IsCharging     bool          `json:"is_charging"`
	Queue          int32         `json:"queue"`
	LastOnlineDate *int64        `json:"last_online_date"`
	ToSim          int32         `json:"to_sim"`
	SmsDelay       int32         `json:"sms_delay"`
	SimList        []simResponse `json:"sim_list"`
	AgentVersion   *string       `json:"agent_version"`
	AndroidVersion *string       `json:"android_version"`
	AndroidID      *string       `json:"android_id"`
}

func deviceToResponse(d *entity.Device) deviceResponse {
	sims := make([]simResponse, 0, len(d.SimList))
	for _, s := range d.SimList {
		sims = append(sims, simResponse{
			ID:             s.ID,
			Slot:           s.Slot,
			Operator:       s.Operator,
			SubscriptionID: s.SubscriptionID,
			CarrierID:      s.CarrierID,
			PhoneNumber:    s.PhoneNumber,
		})
	}

	resp := deviceResponse{
		DeviceID:       d.ID.String(),
		ShortID:        d.ShortID,
		Name:           d.Name,
		IsOnline:       d.IsOnline,
		IsActive:       d.IsActive,
		Battery:        d.Battery,
		IsCharging:     d.IsCharging,
		Queue:          d.Queue,
		ToSim:          d.ToSim,
		SmsDelay:       d.SmsDelay,
		SimList:        sims,
		AgentVersion:   d.AgentVersion,
		AndroidVersion: d.AndroidVersion,
		AndroidID:      d.AndroidID,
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
		h.log.Error("generate binding code failed", zap.Error(err))
		common.RespondInternalError(c)
		return
	}

	connectURL, _ := url.JoinPath(h.apiURL, "connect", bc.ID.String())
	
	c.JSON(http.StatusOK, connectLinkResponse{
		ConnectURL: connectURL,
		ExpiresAt:  bc.ExpiresAt.Unix(),
	})
}

// GetAllDevices godoc
//
//	@Summary	Список устройств
//	@Tags		devices
//	@Produce	json
//	@Success	200	{array}		deviceResponse
//	@Failure	401	{object}	common.ErrorResponse
//	@Failure	500	{object}	common.ErrorResponse
//	@Security	sessionAuth
//	@Security	apiKeyAuth
//	@Router		/devices [get]
func (h *DevicesHandler) GetAllDevices(c *gin.Context) {
	userIDVal, ok := c.Get("user_id")
	if !ok {
		common.RespondUnauthorized(c)
		return
	}
	userID := userIDVal.(uuid.UUID)

	devices, err := h.svc.ListDevices(c.Request.Context(), userID)
	if err != nil {
		h.log.Error("list devices failed", zap.Error(err))
		common.RespondInternalError(c)
		return
	}

	resp := make([]deviceResponse, 0, len(devices))
	for _, d := range devices {
		resp = append(resp, deviceToResponse(d))
	}
	c.JSON(http.StatusOK, resp)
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
		h.log.Error("get device failed", zap.String("id", id.String()), zap.Error(err))
		common.RespondInternalError(c)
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

	if err := h.svc.EditDevice(c.Request.Context(), id, userID, req.IsActive, req.ToSim, req.SmsDelay, req.Name); err != nil {
		h.log.Error("edit device failed", zap.String("id", id.String()), zap.Error(err))
		common.RespondInternalError(c)
		return
	}

	if req.IsActive != nil {
		h.sender.SendDeviceState(id, *req.IsActive)
	}

	c.Status(http.StatusNoContent)
}

// DeleteDevice godoc
//
//	@Summary	Удалить устройство
//	@Tags		devices
//	@Param		device_id	path	string	true	"UUID устройства"
//	@Success	204
//	@Failure	400	{object}	common.ErrorResponse
//	@Failure	401	{object}	common.ErrorResponse
//	@Failure	500	{object}	common.ErrorResponse
//	@Security	sessionAuth
//	@Security	apiKeyAuth
//	@Security	deviceToken
//	@Router		/devices/{device_id} [delete]
func (h *DevicesHandler) DeleteDevice(c *gin.Context) {
	id := c.MustGet("device_id").(uuid.UUID)

	var userID uuid.UUID
	if deviceVal, exists := c.Get("device"); exists {
		device := deviceVal.(*entity.Device)
		userID = device.UserID
	} else if userIDVal, exists := c.Get("user_id"); exists {
		userID = userIDVal.(uuid.UUID)
	} else {
		common.RespondUnauthorized(c)
		return
	}

	if err := h.svc.DeleteDevice(c.Request.Context(), id, userID); err != nil {
		h.log.Error("delete device failed", zap.String("id", id.String()), zap.Error(err))
		common.RespondInternalError(c)
		return
	}

	h.hub.Unregister(id)
	h.smsSvc.DispatchNextSmsForUser(c.Request.Context(), userID)

	c.Status(http.StatusNoContent)
}

// RestartDevice godoc
//
//	@Summary	Перезапустить агент на устройстве
//	@Tags		devices
//	@Param		device_id	path	string	true	"UUID устройства"
//	@Success	204
//	@Failure	400	{object}	common.ErrorResponse
//	@Failure	401	{object}	common.ErrorResponse
//	@Failure	404	{object}	common.ErrorResponse
//	@Failure	409	{object}	common.ErrorResponse
//	@Security	sessionAuth
//	@Router		/devices/{device_id}/restart [post]
func (h *DevicesHandler) RestartDevice(c *gin.Context) {
	id := c.MustGet("device_id").(uuid.UUID)

	userIDVal, ok := c.Get("user_id")
	if !ok {
		common.RespondUnauthorized(c)
		return
	}
	userID := userIDVal.(uuid.UUID)

	if _, err := h.svc.GetByID(c.Request.Context(), id, userID); err != nil {
		if errors.Is(err, apperr.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "device not found"})
			return
		}
		common.RespondInternalError(c)
		return
	}

	if !h.sender.SendRestartCommand(id) {
		c.JSON(http.StatusConflict, gin.H{"error": "device is not online"})
		return
	}

	c.Status(http.StatusNoContent)
}
