package handler

import (
	"context"
	"errors"
	"net/http"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/shared"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type DeviceServiceInterface interface {
	ListDevices(ctx context.Context, userID uuid.UUID) ([]*entity.Device, error)
	GetByID(ctx context.Context, id, userID uuid.UUID) (*entity.Device, error)
	EditDevice(ctx context.Context, id, userID uuid.UUID, isActive *bool, toSim *int32, smsDelay *int32) error
	DeleteDevice(ctx context.Context, id, userID uuid.UUID) error
	GenerateBindingCode(ctx context.Context, userID uuid.UUID) (*entity.DeviceBindingCode, error)
	BindDevice(ctx context.Context, code, name string) (*entity.Device, string, error)
}

/*
TODO: DeviceHubInterface - вынести в сервис
*/

type DeviceHubInterface interface {
	SendRestartCommand(deviceID uuid.UUID) bool
}

type DevicesHandler struct {
	svc DeviceServiceInterface
	hub DeviceHubInterface
	log *zap.Logger
}

func NewDevicesHandler(svc DeviceServiceInterface, hub DeviceHubInterface, log *zap.Logger) *DevicesHandler {
	return &DevicesHandler{svc: svc, hub: hub, log: log.Named("devices-handler")}
}

// ── Request / Response structs ────────────────────────────────────────

type editDeviceRequest struct {
	IsActive *bool  `json:"is_active"`
	ToSim    *int32 `json:"to_sim"`
	SmsDelay *int32 `json:"sms_delay"`
}

type bindDeviceRequest struct {
	Code string `json:"code" binding:"required"`
	Name string `json:"name" binding:"required"`
}

type bindingCodeResponse struct {
	Code      string `json:"code"`
	ExpiresAt int64  `json:"expires_at"`
}

type bindDeviceResponse struct {
	DeviceID    string `json:"device_id"`
	DeviceToken string `json:"device_token"`
}

type simResponse struct {
	Slot     int    `json:"slot"`
	Operator string `json:"operator"`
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
}

func deviceToResponse(d *entity.Device) deviceResponse {
	sims := make([]simResponse, 0, len(d.SimList))
	for _, s := range d.SimList {
		sims = append(sims, simResponse{Slot: s.Slot, Operator: s.Operator})
	}

	resp := deviceResponse{
		DeviceID:   d.ID.String(),
		ShortID:    d.ShortID,
		Name:       d.Name,
		IsOnline:   d.IsOnline,
		IsActive:   d.IsActive,
		Battery:    d.Battery,
		IsCharging: d.IsCharging,
		Queue:      d.Queue,
		ToSim:      d.ToSim,
		SmsDelay:   d.SmsDelay,
		SimList:    sims,
	}
	if d.LastOnlineAt != nil {
		ts := d.LastOnlineAt.Unix()
		resp.LastOnlineDate = &ts
	}
	return resp
}

// ── Handlers ──────────────────────────────────────────────────────────

// GenerateBindingCode godoc
//
//	@Summary	Генерация кода привязки устройства
//	@Tags		devices
//	@Produce	json
//	@Success	200	{object}	bindingCodeResponse
//	@Failure	401	{object}	shared.ErrorResponse
//	@Failure	500	{object}	shared.ErrorResponse
//	@Security	sessionAuth
//	@Router		/devices/generate-binding-code [post]
func (h *DevicesHandler) GenerateBindingCode(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)

	bc, err := h.svc.GenerateBindingCode(c.Request.Context(), userID)
	if err != nil {
		h.log.Error("generate binding code failed", zap.Error(err))
		shared.RespondInternalError(c)
		return
	}

	c.JSON(http.StatusOK, bindingCodeResponse{
		Code:      bc.Code,
		ExpiresAt: bc.ExpiresAt.Unix(),
	})
}

// Bind godoc
//
//	@Summary	Привязка устройства к аккаунту
//	@Tags		devices
//	@Accept		json
//	@Produce	json
//	@Param		request	body		bindDeviceRequest	true	"Код привязки и название"
//	@Success	200		{object}	bindDeviceResponse
//	@Failure	400		{object}	shared.ErrorResponse
//	@Failure	500		{object}	shared.ErrorResponse
//	@Router		/devices/bind [post]
func (h *DevicesHandler) Bind(c *gin.Context) {
	var req bindDeviceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		shared.RespondInvalidRequest(c, err.Error())
		return
	}

	device, plainToken, err := h.svc.BindDevice(c.Request.Context(), req.Code, req.Name)
	if err != nil {
		if errors.Is(err, apperr.ErrNotFound) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid or expired binding code"})
			return
		}
		h.log.Error("bind device failed", zap.Error(err))
		shared.RespondInternalError(c)
		return
	}

	c.JSON(http.StatusOK, bindDeviceResponse{
		DeviceID:    device.ID.String(),
		DeviceToken: plainToken,
	})
}

// GetAllDevices godoc
//
//	@Summary	Список устройств
//	@Tags		devices
//	@Produce	json
//	@Success	200	{array}		deviceResponse
//	@Failure	401	{object}	shared.ErrorResponse
//	@Failure	500	{object}	shared.ErrorResponse
//	@Security	sessionAuth
//	@Security	apiKeyAuth
//	@Router		/devices [get]
func (h *DevicesHandler) GetAllDevices(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)

	devices, err := h.svc.ListDevices(c.Request.Context(), userID)
	if err != nil {
		h.log.Error("list devices failed", zap.Error(err))
		shared.RespondInternalError(c)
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
//	@Failure	400			{object}	shared.ErrorResponse
//	@Failure	401			{object}	shared.ErrorResponse
//	@Failure	404			{object}	shared.ErrorResponse
//	@Failure	500			{object}	shared.ErrorResponse
//	@Security	sessionAuth
//	@Security	apiKeyAuth
//	@Router		/devices/{device_id} [get]
func (h *DevicesHandler) GetDevice(c *gin.Context) {
	id, err := uuid.Parse(c.Param("device_id"))
	if err != nil {
		shared.RespondInvalidRequest(c, "invalid device_id format")
		return
	}

	userID := c.MustGet("user_id").(uuid.UUID)

	device, err := h.svc.GetByID(c.Request.Context(), id, userID)
	if err != nil {
		if errors.Is(err, apperr.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "device not found"})
			return
		}
		h.log.Error("get device failed", zap.String("id", c.Param("device_id")), zap.Error(err))
		shared.RespondInternalError(c)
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
//	@Failure	400	{object}	shared.ErrorResponse
//	@Failure	401	{object}	shared.ErrorResponse
//	@Failure	500	{object}	shared.ErrorResponse
//	@Security	sessionAuth
//	@Security	apiKeyAuth
//	@Router		/devices/{device_id} [patch]
func (h *DevicesHandler) EditDevice(c *gin.Context) {
	id, err := uuid.Parse(c.Param("device_id"))
	if err != nil {
		shared.RespondInvalidRequest(c, "invalid device_id format")
		return
	}

	var req editDeviceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		shared.RespondInvalidRequest(c, err.Error())
		return
	}

	userID := c.MustGet("user_id").(uuid.UUID)

	if err := h.svc.EditDevice(c.Request.Context(), id, userID, req.IsActive, req.ToSim, req.SmsDelay); err != nil {
		h.log.Error("edit device failed", zap.String("id", c.Param("device_id")), zap.Error(err))
		shared.RespondInternalError(c)
		return
	}

	c.Status(http.StatusNoContent)
}

// DeleteDevice godoc
//
//	@Summary	Удалить устройство
//	@Tags		devices
//	@Param		device_id	path	string	true	"UUID устройства"
//	@Success	204
//	@Failure	400	{object}	shared.ErrorResponse
//	@Failure	401	{object}	shared.ErrorResponse
//	@Failure	500	{object}	shared.ErrorResponse
//	@Security	sessionAuth
//	@Security	apiKeyAuth
//	@Router		/devices/{device_id} [delete]
func (h *DevicesHandler) DeleteDevice(c *gin.Context) {
	id, err := uuid.Parse(c.Param("device_id"))
	if err != nil {
		shared.RespondInvalidRequest(c, "invalid device_id format")
		return
	}

	userID := c.MustGet("user_id").(uuid.UUID)

	if err := h.svc.DeleteDevice(c.Request.Context(), id, userID); err != nil {
		h.log.Error("delete device failed", zap.String("id", c.Param("device_id")), zap.Error(err))
		shared.RespondInternalError(c)
		return
	}

	c.Status(http.StatusNoContent)
}

// RestartDevice godoc
//
//	@Summary	Перезапустить агент на устройстве
//	@Tags		devices
//	@Param		device_id	path	string	true	"UUID устройства"
//	@Success	204
//	@Failure	400	{object}	shared.ErrorResponse
//	@Failure	401	{object}	shared.ErrorResponse
//	@Failure	404	{object}	shared.ErrorResponse
//	@Failure	409	{object}	shared.ErrorResponse
//	@Security	sessionAuth
//	@Router		/devices/{device_id}/restart [post]
func (h *DevicesHandler) RestartDevice(c *gin.Context) {
	id, err := uuid.Parse(c.Param("device_id"))
	if err != nil {
		shared.RespondInvalidRequest(c, "invalid device_id format")
		return
	}

	userID := c.MustGet("user_id").(uuid.UUID)

	if _, err := h.svc.GetByID(c.Request.Context(), id, userID); err != nil {
		if errors.Is(err, apperr.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "device not found"})
			return
		}
		shared.RespondInternalError(c)
		return
	}

	if !h.hub.SendRestartCommand(id) {
		c.JSON(http.StatusConflict, gin.H{"error": "device is not online"})
		return
	}

	c.Status(http.StatusNoContent)
}
