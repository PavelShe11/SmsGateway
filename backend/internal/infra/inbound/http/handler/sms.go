package handler

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/shared"
	"github.com/PavelShe11/SmsGateway/backend/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// SmsServiceInterface — интерфейс, нужный SMS-обработчикам.
// *service.SmsService удовлетворяет ему неявно.
type SmsServiceInterface interface {
	Send(ctx context.Context, userID uuid.UUID, message, phoneNumber string, deviceID *uuid.UUID, toSim *int32) (uuid.UUID, error)
	GetByID(ctx context.Context, id, userID uuid.UUID) (*entity.Sms, error)
	UpdateStatus(ctx context.Context, id, userID uuid.UUID, status string) error
	Delete(ctx context.Context, id, userID uuid.UUID) error
	List(ctx context.Context, params service.ListSmsParams) ([]*entity.Sms, int64, error)
}

type SmsHandler struct {
	svc SmsServiceInterface
	log *zap.Logger
}

func NewSmsHandler(svc SmsServiceInterface, log *zap.Logger) *SmsHandler {
	return &SmsHandler{svc: svc, log: log.Named("sms-handler")}
}

// ── Request / Response structs ────────────────────────────────────────────────

type sendSmsRequest struct {
	Message     string  `json:"message" binding:"required"`
	PhoneNumber string  `json:"phone_number" binding:"required"`
	DeviceID    *string `json:"device_id"`
	ToSim       *int32  `json:"to_sim"`
}

type getSmsRequest struct {
	ID string `json:"id" binding:"required"`
}

type updateSmsStatusRequest struct {
	Status string `json:"status" binding:"required"`
}

type deleteSmsRequest struct {
	ID string `json:"id" binding:"required"`
}

type listSmsRequest struct {
	Page         int32    `json:"page"`
	PageSize     int32    `json:"page_size"`
	Search       string   `json:"search"`
	FilterStatus []string `json:"filter_status"`
	FilterPhone  string   `json:"filter_phone"`
	FilterDevice string   `json:"filter_device"`
	DateFrom     *string  `json:"date_from"`
	DateTo       *string  `json:"date_to"`
	SortDesc     bool     `json:"sort_desc"`
}

type smsResponse struct {
	ID             string  `json:"id"`
	Message        string  `json:"message"`
	PhoneNumber    string  `json:"phone_number"`
	Direction      string  `json:"direction"`
	Status         string  `json:"status"`
	DeviceID       *string `json:"device_id,omitempty"`
	DeviceTookID   *string `json:"device_took_id,omitempty"`
	DeviceTookName *string `json:"device_took_name,omitempty"`
	ToSim          *int32  `json:"to_sim,omitempty"`
	CreatedAt      string  `json:"created_at"`
	UpdatedAt      string  `json:"updated_at"`
}

type listSmsResponse struct {
	Pagination paginationResponse `json:"pagination"`
	SmsList    []smsResponse      `json:"sms_list"`
}

type paginationResponse struct {
	Page     int32 `json:"page"`
	PageSize int32 `json:"page_size"`
	Total    int64 `json:"total"`
}

func smsToResponse(s *entity.Sms) smsResponse {
	r := smsResponse{
		ID:             s.ID.String(),
		Message:        s.Message,
		PhoneNumber:    s.PhoneNumber,
		Direction:      string(s.Direction),
		Status:         string(s.Status),
		ToSim:          s.ToSim,
		DeviceTookName: s.DeviceTookName,
		CreatedAt:      s.CreatedAt.Format(time.RFC3339),
		UpdatedAt:      s.UpdatedAt.Format(time.RFC3339),
	}
	if s.DeviceID != nil {
		v := s.DeviceID.String()
		r.DeviceID = &v
	}
	if s.DeviceTookID != nil {
		v := s.DeviceTookID.String()
		r.DeviceTookID = &v
	}
	return r
}

// ── Handlers ──────────────────────────────────────────────────────────────────

// Send godoc
//
//	@Summary		Отправить SMS
//	@Description	Создаёт исходящее SMS со статусом pending и ставит его в очередь на отправку.
//	@Tags			sms
//	@Accept			json
//	@Produce		json
//	@Param			request	body		sendSmsRequest	true	"Параметры отправки"
//	@Success		201		{object}	map[string]string
//	@Failure		400		{object}	shared.ErrorResponse
//	@Failure		401		{object}	shared.ErrorResponse
//	@Failure		500		{object}	shared.ErrorResponse
//	@Security		sessionAuth
//	@Security		apiKeyAuth
//	@Router			/sms/send [post]
func (h *SmsHandler) Send(c *gin.Context) {
	var req sendSmsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.log.Warn("invalid send-sms request", zap.Error(err))
		shared.RespondInvalidRequest(c, err.Error())
		return
	}

	userID := c.MustGet("user_id").(uuid.UUID)

	var deviceID *uuid.UUID
	if req.DeviceID != nil {
		parsed, err := uuid.Parse(*req.DeviceID)
		if err != nil {
			shared.RespondInvalidRequest(c, "invalid device_id format")
			return
		}
		deviceID = &parsed
	}

	id, err := h.svc.Send(c.Request.Context(), userID, req.Message, req.PhoneNumber, deviceID, req.ToSim)
	if err != nil {
		h.log.Error("send sms failed", zap.Error(err))
		shared.RespondInternalError(c)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"id": id.String()})
}

// Get godoc
//
//	@Summary		Получить SMS по ID
//	@Description	Возвращает SMS по его идентификатору (только для владельца).
//	@Tags			sms
//	@Accept			json
//	@Produce		json
//	@Param			request	body		getSmsRequest	true	"ID сообщения"
//	@Success		200		{object}	smsResponse
//	@Failure		400		{object}	shared.ErrorResponse
//	@Failure		401		{object}	shared.ErrorResponse
//	@Failure		404		{object}	shared.ErrorResponse
//	@Failure		500		{object}	shared.ErrorResponse
//	@Security		sessionAuth
//	@Security		apiKeyAuth
//	@Router			/sms/get [post]
func (h *SmsHandler) Get(c *gin.Context) {
	var req getSmsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.log.Warn("invalid get-sms request", zap.Error(err))
		shared.RespondInvalidRequest(c, err.Error())
		return
	}

	id, err := uuid.Parse(req.ID)
	if err != nil {
		shared.RespondInvalidRequest(c, "invalid id format")
		return
	}

	userID := c.MustGet("user_id").(uuid.UUID)

	sms, err := h.svc.GetByID(c.Request.Context(), id, userID)
	if err != nil {
		if errors.Is(err, apperr.ErrSmsNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "sms not found"})
			return
		}
		h.log.Error("get sms failed", zap.String("id", req.ID), zap.Error(err))
		shared.RespondInternalError(c)
		return
	}

	c.JSON(http.StatusOK, smsToResponse(sms))
}

// UpdateStatus godoc
//
//	@Summary		Обновить статус SMS
//	@Description	Изменяет статус SMS по ID из URL-параметра.
//	@Tags			sms
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string					true	"UUID сообщения"
//	@Param			request	body		updateSmsStatusRequest	true	"Новый статус"
//	@Success		204
//	@Failure		400		{object}	shared.ErrorResponse
//	@Failure		401		{object}	shared.ErrorResponse
//	@Failure		422		{object}	shared.ErrorResponse
//	@Failure		500		{object}	shared.ErrorResponse
//	@Security		sessionAuth
//	@Security		apiKeyAuth
//	@Router			/sms/{id}/status [patch]
func (h *SmsHandler) UpdateStatus(c *gin.Context) {
	rawID := c.Param("id")
	id, err := uuid.Parse(rawID)
	if err != nil {
		shared.RespondInvalidRequest(c, "invalid id format")
		return
	}

	var req updateSmsStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.log.Warn("invalid update-status request", zap.Error(err))
		shared.RespondInvalidRequest(c, err.Error())
		return
	}

	userID := c.MustGet("user_id").(uuid.UUID)

	if err := h.svc.UpdateStatus(c.Request.Context(), id, userID, req.Status); err != nil {
		if errors.Is(err, apperr.ErrInvalidSmsStatus) {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "invalid sms status transition"})
			return
		}
		h.log.Error("update sms status failed", zap.String("id", rawID), zap.Error(err))
		shared.RespondInternalError(c)
		return
	}

	c.Status(http.StatusNoContent)
}

// Delete godoc
//
//	@Summary		Удалить SMS
//	@Description	Удаляет SMS по идентификатору (только для владельца).
//	@Tags			sms
//	@Accept			json
//	@Produce		json
//	@Param			request	body	deleteSmsRequest	true	"ID сообщения"
//	@Success		204
//	@Failure		400	{object}	shared.ErrorResponse
//	@Failure		401	{object}	shared.ErrorResponse
//	@Failure		500	{object}	shared.ErrorResponse
//	@Security		sessionAuth
//	@Security		apiKeyAuth
//	@Router			/sms/del [delete]
func (h *SmsHandler) Delete(c *gin.Context) {
	var req deleteSmsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.log.Warn("invalid delete-sms request", zap.Error(err))
		shared.RespondInvalidRequest(c, err.Error())
		return
	}

	id, err := uuid.Parse(req.ID)
	if err != nil {
		shared.RespondInvalidRequest(c, "invalid id format")
		return
	}

	userID := c.MustGet("user_id").(uuid.UUID)

	if err := h.svc.Delete(c.Request.Context(), id, userID); err != nil {
		h.log.Error("delete sms failed", zap.String("id", req.ID), zap.Error(err))
		shared.RespondInternalError(c)
		return
	}

	c.Status(http.StatusNoContent)
}

// List godoc
//
//	@Summary		Список SMS
//	@Description	Возвращает постраничный список SMS с фильтрацией и сортировкой.
//	@Tags			sms
//	@Accept			json
//	@Produce		json
//	@Param			request	body		listSmsRequest	false	"Параметры фильтрации и пагинации"
//	@Success		200		{object}	listSmsResponse
//	@Failure		400		{object}	shared.ErrorResponse
//	@Failure		401		{object}	shared.ErrorResponse
//	@Failure		500		{object}	shared.ErrorResponse
//	@Security		sessionAuth
//	@Security		apiKeyAuth
//	@Router			/sms [post]
func (h *SmsHandler) List(c *gin.Context) {
	var req listSmsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.log.Warn("invalid list-sms request", zap.Error(err))
		shared.RespondInvalidRequest(c, err.Error())
		return
	}

	if req.Page < 1 {
		req.Page = 1
	}
	if req.PageSize < 1 {
		req.PageSize = 20
	}

	userID := c.MustGet("user_id").(uuid.UUID)

	params := service.ListSmsParams{
		UserID:       userID,
		Page:         req.Page,
		PageSize:     req.PageSize,
		Search:       req.Search,
		FilterStatus: req.FilterStatus,
		FilterPhone:  req.FilterPhone,
		FilterDevice: req.FilterDevice,
		SortDesc:     req.SortDesc,
	}

	if req.DateFrom != nil && *req.DateFrom != "" {
		t, err := time.Parse(time.RFC3339, *req.DateFrom)
		if err != nil {
			shared.RespondInvalidRequest(c, "invalid date_from format, expected RFC3339")
			return
		}
		params.DateFrom = &t
	}
	if req.DateTo != nil && *req.DateTo != "" {
		t, err := time.Parse(time.RFC3339, *req.DateTo)
		if err != nil {
			shared.RespondInvalidRequest(c, "invalid date_to format, expected RFC3339")
			return
		}
		params.DateTo = &t
	}

	smsList, total, err := h.svc.List(c.Request.Context(), params)
	if err != nil {
		h.log.Error("list sms failed", zap.Error(err))
		shared.RespondInternalError(c)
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
		SmsList: responses,
	})
}
