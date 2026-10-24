package handler

import (
	"context"
	"errors"
	"github.com/PavelShe11/SmsGateway/backend/utils/logger"
	"net/http"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common"
	"github.com/PavelShe11/SmsGateway/backend/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
)

// traceSms помечает спан запроса id SMS — по этому атрибуту в Tempo находится весь путь
// SMS: создание, проход, доставка и отчёты телефона.
func traceSms(c *gin.Context, id string) {
	c.Set("sms_id", id) // строка доступа и спан запроса берут его из контекста
	trace.SpanFromContext(c.Request.Context()).SetAttributes(attribute.String("sms_id", id))
}

type SmsServiceInterface interface {
	Send(ctx context.Context, userID uuid.UUID, message, correspondentPhoneNumber string, requestedDeviceID *uuid.UUID, requestedSimID *uuid.UUID, fromPhoneNumber *string) (uuid.UUID, error)
	GetByID(ctx context.Context, id, userID uuid.UUID) (*entity.Sms, error)
	UpdateStatus(ctx context.Context, id, userID uuid.UUID, status entity.SmsStatus, errMsg *string) error
	UpdateDeviceTook(ctx context.Context, params service.UpdateDeviceTookParams) error
	UpdateDeviceTookBatch(ctx context.Context, userID, deviceID uuid.UUID, reports []service.DeviceReport) ([]error, error)
	CreateIncoming(ctx context.Context, userID, deviceID uuid.UUID, simID *uuid.UUID, phone, message string) (*entity.Sms, error)
	CreateIncomingBatch(ctx context.Context, userID, deviceID uuid.UUID, items []service.IncomingItem) error
	Delete(ctx context.Context, id, userID uuid.UUID) error
	List(ctx context.Context, params service.ListSmsParams) ([]*entity.Sms, error)
	CountByStatus(ctx context.Context, params service.ListSmsParams) (map[string]int64, error)
}

// SimClaimer резолвит SIM устройства по снимку, присланному вместе с входящей SMS
// (claim/reject/upsert — та же бизнес-логика, что и у heartbeat-синка, см. DeviceService).
type SimClaimer interface {
	ClaimSimForIncomingSms(ctx context.Context, deviceID uuid.UUID, sim entity.SimInfo) (*uuid.UUID, error)
}

type SmsHandler struct {
	svc        SmsServiceInterface
	simClaimer SimClaimer
	log        *zap.Logger
}

const errInvalidSimID = "invalid sim_id format"
const errInvalidRequestedSimID = "invalid requested_sim_id format"

func NewSmsHandler(svc SmsServiceInterface, simClaimer SimClaimer, log *zap.Logger) *SmsHandler {
	return &SmsHandler{svc: svc, simClaimer: simClaimer, log: log.Named("sms-handler")}
}

// ── Request / Response structs ────────────────────────────────────────────────

type sendSmsRequest struct {
	Message                  string  `json:"message" binding:"required"`
	CorrespondentPhoneNumber string  `json:"correspondent_phone_number" binding:"required"`
	RequestedDeviceID        *string `json:"requested_device_id"`
	RequestedSimID           *string `json:"requested_sim_id"`
	FromPhoneNumber          *string `json:"from_phone_number"`
}

type updateSmsStatusRequest struct {
	Status  string  `json:"status" binding:"required"`
	Error   *string `json:"error"`
	SimID   *string `json:"sim_id"`
	SimSlot *int32  `json:"sim_slot"`
}

type smsStatusItem struct {
	SmsID   string  `json:"sms_id" binding:"required"`
	Status  string  `json:"status" binding:"required"`
	Error   *string `json:"error"`
	SimID   *string `json:"sim_id"`
	SimSlot *int32  `json:"sim_slot"`
}

type updateSmsStatusesRequest struct {
	Items []smsStatusItem `json:"items" binding:"required,min=1,max=500,dive"`
}

type smsStatusResult struct {
	SmsID  string `json:"sms_id"`
	Result string `json:"result" enums:"applied,conflict,already_handed,rejected"`
}

type updateSmsStatusesResponse struct {
	// Results — исход по каждому элементу в порядке запроса. Досылать повторно нужно только
	// rejected; conflict и already_handed — то, что у PATCH было 409.
	Results []smsStatusResult `json:"results"`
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
	RequestedDeviceID        *string `json:"requested_device_id,omitempty"`
	RequestedSimID           *string `json:"requested_sim_id,omitempty"`
	AssignedDeviceID         *string `json:"assigned_device_id,omitempty"`
	DeviceTookID             *string `json:"device_took_id,omitempty"`
	DeviceTookName           *string `json:"device_took_name,omitempty"`
	SimTookID                *string `json:"sim_took_id,omitempty"`
	SimTookSlot              *int32  `json:"sim_took_slot,omitempty"`
	CreatedAt                string  `json:"created_at"`
	UpdatedAt                string  `json:"updated_at"`
}

type listSmsResponse struct {
	Pagination paginationResponse `json:"pagination"`
	SmsList    []smsResponse      `json:"sms_list"`
}

type paginationResponse struct {
	Page     int32 `json:"page"`
	PageSize int32 `json:"page_size"`
}

// smsCountersResponse — счётчики SMS по статусам в рамках фильтров запроса (поиск,
// направление, устройство, даты), кроме фильтра статуса и пагинации.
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
	if s.RequestedDeviceID != nil {
		v := s.RequestedDeviceID.String()
		r.RequestedDeviceID = &v
	}
	if s.AssignedDeviceID != nil {
		v := s.AssignedDeviceID.String()
		r.AssignedDeviceID = &v
	}
	if s.DeviceTookID != nil {
		v := s.DeviceTookID.String()
		r.DeviceTookID = &v
	}
	if s.RequestedSimID != nil {
		v := s.RequestedSimID.String()
		r.RequestedSimID = &v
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
//	@Description	Устройство-отправитель можно задать явно через requested_device_id/requested_sim_id,
//	@Description	либо указать from_phone_number — номер конкретной SIM-карты; from_phone_number
//	@Description	взаимоисключающе с requested_device_id и requested_sim_id. Если ничего не указано,
//	@Description	устройство выбирается автоматически. Указанные
//	@Description	requested_device_id/requested_sim_id/from_phone_number должны быть привязаны
//	@Description	к аккаунту отправителя, иначе — 400.
//	@Tags			sms
//	@Accept			json
//	@Produce		json
//	@Param			request	body		sendSmsRequest	true	"Параметры отправки"
//	@Success		201		{object}	map[string]string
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

	var requestedDeviceID *uuid.UUID
	if req.RequestedDeviceID != nil {
		parsed, err := uuid.Parse(*req.RequestedDeviceID)
		if err != nil {
			common.RespondInvalidRequest(c, "invalid requested_device_id format")
			return
		}
		requestedDeviceID = &parsed
	}

	var requestedSimID *uuid.UUID
	if req.RequestedSimID != nil {
		parsed, err := uuid.Parse(*req.RequestedSimID)
		if err != nil {
			common.RespondInvalidRequest(c, errInvalidRequestedSimID)
			return
		}
		requestedSimID = &parsed
	}

	id, err := h.svc.Send(
		c.Request.Context(),
		userID,
		req.Message,
		req.CorrespondentPhoneNumber,
		requestedDeviceID,
		requestedSimID,
		req.FromPhoneNumber,
	)
	if err != nil {
		if errors.Is(err, apperr.ErrDeviceNotOwned) || errors.Is(err, apperr.ErrSimNotOwned) || errors.Is(err, apperr.ErrSimNotOnDevice) ||
			errors.Is(err, apperr.ErrFromPhoneNumberConflict) || errors.Is(err, apperr.ErrFromPhoneNumberNotFound) {
			common.RespondInvalidRequest(c, err.Error())
			return
		}
		logger.Ctx(c.Request.Context(), h.log).Error("send sms failed", zap.Error(err))
		common.RespondUnexpectedError(c, err)
		return
	}

	traceSms(c, id.String())
	c.JSON(http.StatusCreated, gin.H{"id": id.String()})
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
				logger.Ctx(c.Request.Context(), h.log).Warn("claim sim for incoming sms failed", zap.Error(err))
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
		logger.Ctx(c.Request.Context(), h.log).Error("create incoming sms batch failed", zap.Error(err))
		common.RespondUnexpectedError(c, err)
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
	traceSms(c, id.String())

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
		logger.Ctx(c.Request.Context(), h.log).Error("get sms failed", zap.String("id", c.Param("sms_id")), zap.Error(err))
		common.RespondUnexpectedError(c, err)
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
	traceSms(c, rawID)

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
		case errors.Is(err, apperr.ErrSmsAlreadyHanded):
			c.JSON(http.StatusConflict, gin.H{"error": "sms already handed to device"})
		case errors.Is(err, apperr.ErrInvalidSimID):
			common.RespondInvalidRequest(c, errInvalidSimID)
		default:
			logger.Ctx(c.Request.Context(), h.log).Error("update sms status failed", zap.String("sms_id", rawID), zap.Error(err))
			common.RespondUnexpectedError(c, err)
		}
		return
	}

	c.Status(http.StatusNoContent)
}

// UpdateStatuses godoc
//
//	@Summary		Обновить статусы SMS пакетом
//	@Description	Устройство досылает накопленные статусы одним запросом. Каждый элемент применяется отдельно, как в PATCH /sms/{sms_id}; в results — исход по каждому: applied — применён, conflict — переход по дереву уже недопустим, already_handed — SMS выдана другому устройству, rejected — не принят, устройство повторит позже.
//	@Tags			sms
//	@Accept			json
//	@Produce		json
//	@Param			request	body		updateSmsStatusesRequest	true	"Пакет статусов"
//	@Success		200		{object}	updateSmsStatusesResponse
//	@Failure		400		{object}	common.ErrorResponse
//	@Failure		401		{object}	common.ErrorResponse
//	@Failure		503		{object}	common.ErrorResponse
//	@Security		deviceToken
//	@Router			/sms/statuses [post]
func (h *SmsHandler) UpdateStatuses(c *gin.Context) {
	sessionVal, ok := c.Get("device_session")
	if !ok {
		common.RespondUnauthorized(c)
		return
	}
	session := sessionVal.(*entity.DeviceSession)
	device := c.MustGet("device").(*entity.Device)

	var req updateSmsStatusesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.RespondInvalidRequest(c, err.Error())
		return
	}

	// Нечитаемый sms_id — rejected, как 400 у PATCH; в сервис уходят только разобранные отчёты.
	results := make([]smsStatusResult, len(req.Items))
	reports := make([]service.DeviceReport, 0, len(req.Items))
	resultOf := make([]int, 0, len(req.Items)) // индекс в results для каждого отчёта
	for i, item := range req.Items {
		results[i] = smsStatusResult{SmsID: item.SmsID, Result: "rejected"}
		id, err := uuid.Parse(item.SmsID)
		if err != nil {
			continue
		}
		reports = append(reports, service.DeviceReport{
			SmsID:   id,
			SimSlot: item.SimSlot,
			SimID:   item.SimID,
			Status:  entity.SmsStatus(item.Status),
			Error:   item.Error,
		})
		resultOf = append(resultOf, i)
	}

	// Пользователь — владелец сессии, как в UpdateStatus.
	errs, err := h.svc.UpdateDeviceTookBatch(c.Request.Context(), session.UserID, device.ID, reports)
	if err != nil {
		common.RespondUnexpectedError(c, err)
		return
	}
	for j, err := range errs {
		i := resultOf[j]
		switch {
		case err == nil:
			results[i].Result = "applied"
		case errors.Is(err, apperr.ErrInvalidSmsStatus):
			results[i].Result = "conflict"
		case errors.Is(err, apperr.ErrSmsAlreadyHanded):
			results[i].Result = "already_handed"
		case errors.Is(err, apperr.ErrInvalidSimID):
			// как 400 у PATCH: rejected, устройство повторит
		case errors.Is(err, apperr.ErrDBUnavailable):
			// Отчёт упал на повторе по одному: остальные упадут так же.
			common.RespondUnexpectedError(c, err)
			return
		default:
			// Как 500 у PATCH, но только для этого элемента: один битый статус не должен
			// навсегда застопорить всю очередь агента.
			logger.Ctx(c.Request.Context(), h.log).Error("update sms status in batch failed",
				zap.String("sms_id", req.Items[i].SmsID), zap.Error(err))
		}
	}
	c.JSON(http.StatusOK, updateSmsStatusesResponse{Results: results})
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
	traceSms(c, id.String())

	userIDVal, ok := c.Get("user_id")
	if !ok {
		common.RespondUnauthorized(c)
		return
	}
	userID := userIDVal.(uuid.UUID)

	if err := h.svc.Delete(c.Request.Context(), id, userID); err != nil {
		logger.Ctx(c.Request.Context(), h.log).Error("delete sms failed", zap.String("sms_id", c.Param("sms_id")), zap.Error(err))
		common.RespondUnexpectedError(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}

// clientGone — клиент разорвал соединение, пока шёл запрос: панель отменяет устаревший запрос списка
// при смене страницы или фильтра. Ответить некому, а оборванный запрос к БД — не сбой сервера:
// без этой проверки каждая отмена писалась бы в лог ошибкой и считалась бы 500.
func clientGone(c *gin.Context) bool {
	if c.Request.Context().Err() == nil {
		return false
	}
	c.Status(499) // как в nginx: клиент закрыл соединение
	return true
}

// listParams разбирает query списка и счётчиков; при ошибке сам отвечает клиенту и возвращает false.
func (h *SmsHandler) listParams(c *gin.Context) (service.ListSmsParams, listSmsRequest, bool) {
	var req listSmsRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		common.RespondInvalidRequest(c, err.Error())
		return service.ListSmsParams{}, req, false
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
		return service.ListSmsParams{}, req, false
	}

	params := service.ListSmsParams{
		UserID:                   userIDVal.(uuid.UUID),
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
			return params, req, false
		}
		params.DateFrom = &t
	}
	if req.DateTo != nil && *req.DateTo != "" {
		t, err := time.Parse(time.RFC3339, *req.DateTo)
		if err != nil {
			common.RespondInvalidRequest(c, "invalid date_to format, expected RFC3339")
			return params, req, false
		}
		params.DateTo = &t
	}
	return params, req, true
}

// List godoc
//
//	@Summary		Список SMS
//	@Description	Только страница записей. Общее число и счётчики по статусам — отдельный запрос GET /sms/counters: он читает все SMS пользователя, и пересчитывать его при каждой смене страницы незачем.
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
	params, req, ok := h.listParams(c)
	if !ok {
		return
	}

	smsList, err := h.svc.List(c.Request.Context(), params)
	if err != nil {
		if clientGone(c) {
			return
		}
		logger.Ctx(c.Request.Context(), h.log).Error("list sms failed", zap.Error(err))
		common.RespondUnexpectedError(c, err)
		return
	}

	responses := make([]smsResponse, 0, len(smsList))
	for _, s := range smsList {
		responses = append(responses, smsToResponse(s))
	}

	c.JSON(http.StatusOK, listSmsResponse{
		Pagination: paginationResponse{Page: req.Page, PageSize: req.PageSize},
		SmsList:    responses,
	})
}

// Counters godoc
//
//	@Summary		Счётчики SMS по статусам
//	@Description	Считаются по тем же фильтрам, что и список, кроме status, page и page_size. Размер выборки для статуса или группы статусов — сумма их счётчиков.
//	@Tags			sms
//	@Produce		json
//	@Param			search		query		string	false	"Поиск по тексту и номеру"
//	@Success		200			{object}	smsCountersResponse
//	@Failure		401			{object}	common.ErrorResponse
//	@Failure		500			{object}	common.ErrorResponse
//	@Security		sessionAuth
//	@Security		apiKeyAuth
//	@Router			/sms/counters [get]
func (h *SmsHandler) Counters(c *gin.Context) {
	params, _, ok := h.listParams(c)
	if !ok {
		return
	}

	byStatus, err := h.svc.CountByStatus(c.Request.Context(), params)
	if err != nil {
		if clientGone(c) {
			return
		}
		logger.Ctx(c.Request.Context(), h.log).Error("count sms by status failed", zap.Error(err))
		common.RespondUnexpectedError(c, err)
		return
	}

	c.JSON(http.StatusOK, smsCountersFromMap(byStatus))
}
