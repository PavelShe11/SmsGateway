package handler

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common"
	"github.com/PavelShe11/SmsGateway/backend/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type SmsServiceInterface interface {
	Send(ctx context.Context, userID uuid.UUID, message, correspondentPhoneNumber string, deviceID *uuid.UUID, simID *uuid.UUID) (uuid.UUID, error)
	GetByID(ctx context.Context, id, userID uuid.UUID) (*entity.Sms, error)
	UpdateStatus(ctx context.Context, id, userID uuid.UUID, status entity.SmsStatus, errMsg *string) error
	UpdateDeviceTook(ctx context.Context, params service.UpdateDeviceTookParams) error
	CreateIncoming(ctx context.Context, userID, deviceID uuid.UUID, simID *uuid.UUID, phone, message string) (*entity.Sms, error)
	CreateIncomingBatch(ctx context.Context, userID, deviceID uuid.UUID, items []service.IncomingItem) error
	Delete(ctx context.Context, id, userID uuid.UUID) error
	List(ctx context.Context, params service.ListSmsParams) ([]*entity.Sms, int64, error)
	CountByStatus(ctx context.Context, userID uuid.UUID) (map[string]int64, error)
}

/*
TODO: Убрать ws.Hab из handler - зивисимости объявляются не в виде конкртеных реализаций а в виде интерфейсов.
TODO: Нужно переработать работу с сервисом. Сервис не должен превращаться ещё один слой репозитория а должен инкапсулировать логику. Логика не должна проинкать в handler
*/

type SimFinder interface {
	GetByUserIDAndPhoneNumber(ctx context.Context, userID uuid.UUID, phoneNumber string) (entity.Sim, error)
}

// SimClaimer резолвит SIM устройства по снимку, присланному вместе с входящей SMS
// (claim/reject/upsert — та же бизнес-логика, что и у heartbeat-синка, см. DeviceService).
type SimClaimer interface {
	ClaimSimForIncomingSms(ctx context.Context, deviceID uuid.UUID, sim entity.SimInfo) (*uuid.UUID, error)
}

type SmsHandler struct {
	svc        SmsServiceInterface
	simFinder  SimFinder
	simClaimer SimClaimer
	log        *zap.Logger
}

const errInvalidSimID = "invalid sim_id format"
const errFromPhoneNumberConflict = "from_phone_number cannot be combined with device_id or sim_id"
const errFromPhoneNumberNotFound = "no SIM found with the given from_phone_number"

func NewSmsHandler(svc SmsServiceInterface, simFinder SimFinder, simClaimer SimClaimer, log *zap.Logger) *SmsHandler {
	return &SmsHandler{svc: svc, simFinder: simFinder, simClaimer: simClaimer, log: log.Named("sms-handler")}
}

// ── Request / Response structs ────────────────────────────────────────────────

type sendSmsRequest struct {
	Message                  string  `json:"message" binding:"required"`
	CorrespondentPhoneNumber string  `json:"correspondent_phone_number" binding:"required"`
	DeviceID                 *string `json:"device_id"`
	SimID                    *string `json:"sim_id"`
	FromPhoneNumber          *string `json:"from_phone_number"`
}

type updateSmsStatusRequest struct {
	Status  string  `json:"status" binding:"required"`
	Error   *string `json:"error"`
	SimID   *string `json:"sim_id"`
	SimSlot *int32  `json:"sim_slot"`
}

// simSnapshotRequest — полный доступный на момент получения SMS снимок принявшей её SIM
// (не просто номер слота, который сам по себе не идентифицирует SIM однозначно).
type simSnapshotRequest struct {
	Slot        int32  `json:"slot"`
	Operator    string `json:"operator"`
	CarrierID   *int32 `json:"carrier_id"`
	PhoneNumber string `json:"phone_number"`
}

type receiveSmsItem struct {
	Message                  string              `json:"message" binding:"required"`
	CorrespondentPhoneNumber string              `json:"correspondent_phone_number" binding:"required"`
	Sim                      *simSnapshotRequest `json:"sim"`
}

type receiveSmsRequest struct {
	Items []receiveSmsItem `json:"items" binding:"required,min=1"`
}

type listSmsRequest struct {
	Page                     int32    `form:"page"`
	PageSize                 int32    `form:"page_size"`
	Search                   string   `form:"search"`
	FilterStatus             []string `form:"status"`
	FilterDirection          string   `form:"direction"`
	FilterCorrespondentPhone string   `form:"correspondent_phone_number"`
	FilterDevice             string   `form:"device"`
	DateFrom                 *string  `form:"date_from"`
	DateTo                   *string  `form:"date_to"`
	SortDesc                 bool     `form:"sort_desc"`
}

type smsResponse struct {
	ID                       string  `json:"id"`
	Message                  string  `json:"message"`
	CorrespondentPhoneNumber string  `json:"correspondent_phone_number"`
	Direction                string  `json:"direction"`
	Status                   string  `json:"status"`
	Error                    *string `json:"error,omitempty"`
	DeviceID                 *string `json:"device_id,omitempty"`
	DeviceTookID             *string `json:"device_took_id,omitempty"`
	DeviceTookName           *string `json:"device_took_name,omitempty"`
	SimID                    *string `json:"sim_id,omitempty"`
	SimTookID                *string `json:"sim_took_id,omitempty"`
	SimTookSlot              *int32  `json:"sim_took_slot,omitempty"`
	CreatedAt                string  `json:"created_at"`
	UpdatedAt                string  `json:"updated_at"`
}

type listSmsResponse struct {
	Pagination paginationResponse  `json:"pagination"`
	Counters   smsCountersResponse `json:"counters"`
	SmsList    []smsResponse       `json:"sms_list"`
}

type paginationResponse struct {
	Page     int32 `json:"page"`
	PageSize int32 `json:"page_size"`
	Total    int64 `json:"total"`
}

// smsCountersResponse — счётчики SMS по статусам за весь аккаунт, без учёта
// фильтров и пагинации текущего запроса.
type smsCountersResponse struct {
	Total         int64 `json:"total"`
	Pending       int64 `json:"pending"`
	Processing    int64 `json:"processing"`
	Sent          int64 `json:"sent"`
	Delivered     int64 `json:"delivered"`
	SendError     int64 `json:"send_error"`
	DeliveryError int64 `json:"delivery_error"`
	Canceled      int64 `json:"canceled"`
}

func smsCountersFromMap(byStatus map[string]int64) smsCountersResponse {
	r := smsCountersResponse{
		Pending:       byStatus[string(entity.SmsStatusPending)],
		Processing:    byStatus[string(entity.SmsStatusProcessing)],
		Sent:          byStatus[string(entity.SmsStatusSent)],
		Delivered:     byStatus[string(entity.SmsStatusDelivered)],
		SendError:     byStatus[string(entity.SmsStatusSendError)],
		DeliveryError: byStatus[string(entity.SmsStatusDeliveryError)],
		Canceled:      byStatus[string(entity.SmsStatusCanceled)],
	}
	for _, count := range byStatus {
		r.Total += count
	}
	return r
}

func smsToResponse(s *entity.Sms) smsResponse {
	r := smsResponse{
		ID:                       s.ID.String(),
		Message:                  s.Message,
		CorrespondentPhoneNumber: s.CorrespondentPhoneNumber,
		Direction:                string(s.Direction),
		Status:                   string(s.Status),
		Error:                    s.Error,
		DeviceTookName:           s.DeviceTookName,
		CreatedAt:                s.CreatedAt.Format(time.RFC3339),
		UpdatedAt:                s.UpdatedAt.Format(time.RFC3339),
	}
	if s.DeviceID != nil {
		v := s.DeviceID.String()
		r.DeviceID = &v
	}
	if s.DeviceTookID != nil {
		v := s.DeviceTookID.String()
		r.DeviceTookID = &v
	}
	if s.SimID != nil {
		v := s.SimID.String()
		r.SimID = &v
	}
	if s.SimTookID != nil {
		v := s.SimTookID.String()
		r.SimTookID = &v
	}
	r.SimTookSlot = s.SimTookSlot
	return r
}

// ── Handlers ──────────────────────────────────────────────────────────────────

// Send godoc
//
//	@Summary		Отправить SMS
//	@Description	Устройство-отправитель можно задать явно через device_id/sim_id, либо указать
//	@Description	from_phone_number — номер конкретной SIM-карты; from_phone_number взаимоисключающе
//	@Description	с device_id и sim_id. Если ничего не указано, устройство выбирается автоматически.
//	@Description	Указанные device_id/sim_id/from_phone_number должны быть привязаны к аккаунту
//	@Description	отправителя, иначе — 400.
//	@Tags			sms
//	@Accept			json
//	@Produce		json
//	@Param			request	body		sendSmsRequest	true	"Параметры отправки"
//	@Success		200		{object}	map[string]string
//	@Failure		400		{object}	common.ErrorResponse
//	@Failure		401		{object}	common.ErrorResponse
//	@Failure		500		{object}	common.ErrorResponse
//	@Security		sessionAuth
//	@Security		apiKeyAuth
//	@Router			/sms/send [post]
func (h *SmsHandler) Send(c *gin.Context) {
	var req sendSmsRequest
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

	var deviceID *uuid.UUID
	if req.DeviceID != nil {
		parsed, err := uuid.Parse(*req.DeviceID)
		if err != nil {
			common.RespondInvalidRequest(c, "invalid device_id format")
			return
		}
		deviceID = &parsed
	}

	var simID *uuid.UUID
	if req.SimID != nil {
		parsed, err := uuid.Parse(*req.SimID)
		if err != nil {
			common.RespondInvalidRequest(c, errInvalidSimID)
			return
		}
		simID = &parsed
	}

	if req.FromPhoneNumber != nil {
		if deviceID != nil || simID != nil {
			common.RespondInvalidRequest(c, errFromPhoneNumberConflict)
			return
		}
		sim, err := h.simFinder.GetByUserIDAndPhoneNumber(c.Request.Context(), userID, *req.FromPhoneNumber)
		if err != nil {
			if errors.Is(err, apperr.ErrNotFound) {
				common.RespondInvalidRequest(c, errFromPhoneNumberNotFound)
				return
			}
			h.log.Error("resolve from_phone_number failed", zap.Error(err))
			common.RespondInternalError(c)
			return
		}
		simID = &sim.ID
	}

	id, err := h.svc.Send(c.Request.Context(), userID, req.Message, req.CorrespondentPhoneNumber, deviceID, simID)
	if err != nil {
		if errors.Is(err, apperr.ErrDeviceNotOwned) || errors.Is(err, apperr.ErrSimNotOwned) || errors.Is(err, apperr.ErrSimNotOnDevice) {
			common.RespondInvalidRequest(c, err.Error())
			return
		}
		h.log.Error("send sms failed", zap.Error(err))
		common.RespondInternalError(c)
		return
	}

	c.JSON(http.StatusOK, gin.H{"id": id.String()})
}

// Receive godoc
//
//	@Summary		Получение входящих SMS от устройства (пакетно)
//	@Tags			sms
//	@Accept			json
//	@Produce		json
//	@Param			request	body	receiveSmsRequest	true	"Пакет входящих SMS: { \"items\": [{\"message\", \"correspondent_phone_number\", \"sim\"?: {\"slot\", \"operator\", \"carrier_id\"?, \"phone_number\"}}] }"
//	@Success		200
//	@Failure		400	{object}	common.ErrorResponse
//	@Failure		401	{object}	common.ErrorResponse
//	@Failure		500	{object}	common.ErrorResponse
//	@Security		deviceToken
//	@Router			/sms/receive [post]
func (h *SmsHandler) Receive(c *gin.Context) {
	var req receiveSmsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.RespondInvalidRequest(c, err.Error())
		return
	}

	deviceVal, ok := c.Get("device")
	if !ok {
		common.RespondUnauthorized(c)
		return
	}
	device := deviceVal.(*entity.Device)
	// WHY: не device.UserID (текущий, возможно nil владелец) — а фиксированный владелец
	// сессии, которым это устройство аутентифицировалось (см. middleware.DeviceTokenAuth).
	session := c.MustGet("device_session").(*entity.DeviceSession)
	userID := session.UserID

	items := make([]service.IncomingItem, 0, len(req.Items))
	for _, item := range req.Items {
		var simID *uuid.UUID
		if item.Sim != nil {
			var phoneNumber *string
			if item.Sim.PhoneNumber != "" {
				phoneNumber = &item.Sim.PhoneNumber
			}
			resolved, err := h.simClaimer.ClaimSimForIncomingSms(c.Request.Context(), device.ID, entity.SimInfo{
				Slot:        int(item.Sim.Slot),
				Operator:    item.Sim.Operator,
				CarrierID:   item.Sim.CarrierID,
				PhoneNumber: phoneNumber,
			})
			if err != nil {
				h.log.Warn("claim sim for incoming sms failed", zap.Error(err))
			} else {
				simID = resolved  
			}
		}
		items = append(items, service.IncomingItem{
			Phone:   item.CorrespondentPhoneNumber,
			Message: item.Message,
			SimID:   simID,
		})
	}

	if err := h.svc.CreateIncomingBatch(c.Request.Context(), userID, device.ID, items); err != nil {
		h.log.Error("create incoming sms batch failed", zap.Error(err))
		common.RespondInternalError(c)
		return
	}

	c.Status(http.StatusOK)
}

// Get godoc
//
//	@Summary		Получить SMS по ID
//	@Tags			sms
//	@Produce		json
//	@Param			sms_id	path		string	true	"UUID сообщения"
//	@Success		200		{object}	smsResponse
//	@Failure		400		{object}	common.ErrorResponse
//	@Failure		401		{object}	common.ErrorResponse
//	@Failure		404		{object}	common.ErrorResponse
//	@Failure		500		{object}	common.ErrorResponse
//	@Security		sessionAuth
//	@Security		apiKeyAuth
//	@Router			/sms/{sms_id} [get]
func (h *SmsHandler) Get(c *gin.Context) {
	id, err := uuid.Parse(c.Param("sms_id"))
	if err != nil {
		common.RespondInvalidRequest(c, "invalid id format")
		return
	}

	userIDVal, ok := c.Get("user_id")
	if !ok {
		common.RespondUnauthorized(c)
		return
	}
	userID := userIDVal.(uuid.UUID)

	sms, err := h.svc.GetByID(c.Request.Context(), id, userID)
	if err != nil {
		if errors.Is(err, apperr.ErrSmsNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "sms not found"})
			return
		}
		h.log.Error("get sms failed", zap.String("id", c.Param("sms_id")), zap.Error(err))
		common.RespondInternalError(c)
		return
	}

	c.JSON(http.StatusOK, smsToResponse(sms))
}

// UpdateStatus godoc
//
//	@Summary		Обновить статус SMS
//	@Description	Устройство подтверждает приём задачи (processing) и сообщает результат (sent/delivered и ошибки). Пользователь может отменить (canceled) только pending SMS.
//	@Tags			sms
//	@Accept			json
//	@Produce		json
//	@Param			sms_id	path	string					true	"UUID сообщения"
//	@Param			request	body	updateSmsStatusRequest	true	"Новый статус"
//	@Success		204
//	@Failure		400	{object}	common.ErrorResponse
//	@Failure		401	{object}	common.ErrorResponse
//	@Failure		409	{object}	common.ErrorResponse
//	@Failure		500	{object}	common.ErrorResponse
//	@Security		sessionAuth
//	@Security		apiKeyAuth
//	@Security		deviceToken
//	@Router			/sms/{sms_id} [patch]
func (h *SmsHandler) UpdateStatus(c *gin.Context) {
	rawID := c.Param("sms_id")
	id, err := uuid.Parse(rawID)
	if err != nil {
		common.RespondInvalidRequest(c, "invalid id format")
		return
	}

	var req updateSmsStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.RespondInvalidRequest(c, err.Error())
		return
	}

	if sessionVal, exists := c.Get("device_session"); exists {
		session := sessionVal.(*entity.DeviceSession)
		device := c.MustGet("device").(*entity.Device)
		err = h.svc.UpdateDeviceTook(c.Request.Context(), service.UpdateDeviceTookParams{
			SmsID: id,
			// WHY: было device.UserID — теперь nullable "текущий владелец"; для PATCH
			// нужен фиксированный владелец сессии (авторизация не зависит от того, кто
			// сейчас владеет физическим устройством).
			UserID:   session.UserID,
			DeviceID: device.ID,
			SimSlot:  req.SimSlot,
			SimID:    req.SimID,
			Status:   entity.SmsStatus(req.Status),
			Error:    req.Error,
		})
	} else if userIDVal, exists := c.Get("user_id"); exists {
		err = h.svc.UpdateStatus(c.Request.Context(), id, userIDVal.(uuid.UUID), entity.SmsStatus(req.Status), req.Error)
	} else {
		common.RespondUnauthorized(c)
		return
	}

	if err != nil {
		switch {
		case errors.Is(err, apperr.ErrInvalidSmsStatus):
			c.JSON(http.StatusConflict, gin.H{"error": "invalid sms status transition"})
		case errors.Is(err, apperr.ErrInvalidSimID):
			common.RespondInvalidRequest(c, errInvalidSimID)
		default:
			h.log.Error("update sms status failed", zap.String("sms_id", rawID), zap.Error(err))
			common.RespondInternalError(c)
		}
		return
	}

	c.Status(http.StatusNoContent)
}

// Delete godoc
//
//	@Summary		Удалить SMS
//	@Tags			sms
//	@Param			sms_id	path	string	true	"UUID сообщения"
//	@Success		204
//	@Failure		400	{object}	common.ErrorResponse
//	@Failure		401	{object}	common.ErrorResponse
//	@Failure		500	{object}	common.ErrorResponse
//	@Security		sessionAuth
//	@Security		apiKeyAuth
//	@Router			/sms/{sms_id} [delete]
func (h *SmsHandler) Delete(c *gin.Context) {
	id, err := uuid.Parse(c.Param("sms_id"))
	if err != nil {
		common.RespondInvalidRequest(c, "invalid id format")
		return
	}

	userIDVal, ok := c.Get("user_id")
	if !ok {
		common.RespondUnauthorized(c)
		return
	}
	userID := userIDVal.(uuid.UUID)

	if err := h.svc.Delete(c.Request.Context(), id, userID); err != nil {
		h.log.Error("delete sms failed", zap.String("sms_id", c.Param("sms_id")), zap.Error(err))
		common.RespondInternalError(c)
		return
	}

	c.Status(http.StatusNoContent)
}

// List godoc
//
//	@Summary		Список SMS
//	@Description	Счётчики (counters) считаются по всем SMS аккаунта и не зависят от фильтров и пагинации запроса.
//	@Tags			sms
//	@Produce		json
//	@Param			page		query		int		true	"Номер страницы"
//	@Param			page_size	query		int		true	"Размер страницы"
//	@Param			search		query		string	false	"Поиск по тексту и номеру"
//	@Success		200			{object}	listSmsResponse
//	@Failure		401			{object}	common.ErrorResponse
//	@Failure		500			{object}	common.ErrorResponse
//	@Security		sessionAuth
//	@Security		apiKeyAuth
//	@Router			/sms [get]
func (h *SmsHandler) List(c *gin.Context) {
	var req listSmsRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		common.RespondInvalidRequest(c, err.Error())
		return
	}

	if req.Page < 1 {
		req.Page = 1
	}
	if req.PageSize < 1 {
		req.PageSize = 20
	}

	userIDVal, ok := c.Get("user_id")
	if !ok {
		common.RespondUnauthorized(c)
		return
	}
	userID := userIDVal.(uuid.UUID)

	params := service.ListSmsParams{
		UserID:                   userID,
		Page:                     req.Page,
		PageSize:                 req.PageSize,
		Search:                   req.Search,
		FilterStatus:             req.FilterStatus,
		FilterDirection:          req.FilterDirection,
		FilterCorrespondentPhone: req.FilterCorrespondentPhone,
		FilterDevice:             req.FilterDevice,
		SortDesc:                 req.SortDesc,
	}

	if req.DateFrom != nil && *req.DateFrom != "" {
		t, err := time.Parse(time.RFC3339, *req.DateFrom)
		if err != nil {
			common.RespondInvalidRequest(c, "invalid date_from format, expected RFC3339")
			return
		}
		params.DateFrom = &t
	}
	if req.DateTo != nil && *req.DateTo != "" {
		t, err := time.Parse(time.RFC3339, *req.DateTo)
		if err != nil {
			common.RespondInvalidRequest(c, "invalid date_to format, expected RFC3339")
			return
		}
		params.DateTo = &t
	}

	smsList, total, err := h.svc.List(c.Request.Context(), params)
	if err != nil {
		h.log.Error("list sms failed", zap.Error(err))
		common.RespondInternalError(c)
		return
	}

	countersByStatus, err := h.svc.CountByStatus(c.Request.Context(), userID)
	if err != nil {
		h.log.Error("count sms by status failed", zap.Error(err))
		common.RespondInternalError(c)
		return
	}

	responses := make([]smsResponse, 0, len(smsList))
	for _, s := range smsList {
		responses = append(responses, smsToResponse(s))
	}

	c.JSON(http.StatusOK, listSmsResponse{
		Pagination: paginationResponse{
			Page:     req.Page,
			PageSize: req.PageSize,
			Total:    total,
		},
		Counters: smsCountersFromMap(countersByStatus),
		SmsList:  responses,
	})
}
