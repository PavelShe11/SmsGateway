package handler

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/PavelShe11/SmsGateway/backend/utils/logger"
	"io"
	"net/http"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type WebhookServiceInterface interface {
	List(ctx context.Context, userID uuid.UUID) ([]*entity.Webhook, error)
	Credentials(userID uuid.UUID, rawURL string) (string, string, error)
	Verify(ctx context.Context, userID uuid.UUID, rawURL string) (bool, error)
	Create(ctx context.Context, userID uuid.UUID, rawURL string, events []string) (*entity.Webhook, error)
	UpdateEvents(ctx context.Context, id, userID uuid.UUID, events []string) (*entity.Webhook, error)
	SetActive(ctx context.Context, id, userID uuid.UUID, isActive bool) error
	Delete(ctx context.Context, id, userID uuid.UUID) error
}

type WebhookHandler struct {
	svc WebhookServiceInterface
	log *zap.Logger
}

func NewWebhookHandler(svc WebhookServiceInterface, log *zap.Logger) *WebhookHandler {
	return &WebhookHandler{svc: svc, log: log.Named("webhook-handler")}
}

// ── Request / Response structs ────────────────────────────────────────────────

type webhookURLRequest struct {
	URL string `json:"url" binding:"required"`
}

type createWebhookRequest struct {
	URL    string   `json:"url" binding:"required"`
	Events []string `json:"events" binding:"required"`
}

type toggleWebhookStatusRequest struct {
	IsActive bool `json:"is_active"`
}

type webhookResponse struct {
	ID             string   `json:"id"`
	URL            string   `json:"url"`
	Events         []string `json:"events"`
	IsActive       bool     `json:"is_active"`
	LastStatusCode *int32   `json:"last_status_code"`
	LastAttemptAt  *int64   `json:"last_attempt_at"`
	CreatedAt      int64    `json:"created_at"`
}

// webhookCredentialsResponse — пара значений для шага 2 модалки. Отдаётся на
// каждый запрос заново: она выводится, а не хранится, и «показать ещё раз»
// ничего не стоит.
type webhookCredentialsResponse struct {
	Token  string `json:"token"`
	Secret string `json:"secret"`
}

type webhookVerifyResponse struct {
	Verified bool `json:"verified"`
}

func webhookToResponse(w *entity.Webhook) webhookResponse {
	r := webhookResponse{
		ID:             w.ID.String(),
		URL:            w.URL,
		Events:         w.Events,
		IsActive:       w.IsActive,
		LastStatusCode: w.LastStatusCode,
		CreatedAt:      w.CreatedAt.Unix(),
	}
	if w.LastAttemptAt != nil {
		ts := w.LastAttemptAt.Unix()
		r.LastAttemptAt = &ts
	}
	return r
}

// webhookErrorStatus переводит доменные ошибки в коды. Отдельной функцией, а не
// в каждом хендлере: один и тот же набор ошибок приходит из Create, Credentials
// и Verify, и расходиться их трактовка не должна.
func (h *WebhookHandler) respondErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, apperr.ErrWebhookInvalidURL),
		errors.Is(err, apperr.ErrWebhookUnknownEvent),
		errors.Is(err, apperr.ErrWebhookNoEvents):
		common.RespondInvalidRequest(c, err.Error())
	case errors.Is(err, apperr.ErrWebhookURLTaken):
		c.JSON(http.StatusConflict, common.ErrorResponse{Error: err.Error()})
	case errors.Is(err, apperr.ErrWebhookLimitReached):
		c.JSON(http.StatusUnprocessableEntity, common.ErrorResponse{Error: err.Error()})
	case errors.Is(err, apperr.ErrWebhookNotVerified):
		c.JSON(http.StatusPreconditionFailed, common.ErrorResponse{Error: err.Error()})
	default:
		logger.Ctx(c.Request.Context(), h.log).Error("webhook request failed", zap.Error(err))
		common.RespondUnexpectedError(c, err)
	}
}

// ── Handlers ──────────────────────────────────────────────────────────────────

// List godoc
//
//	@Summary		Список вебхуков
//	@Tags			webhooks
//	@Produce		json
//	@Success		200	{array}		webhookResponse
//	@Failure		401	{object}	common.ErrorResponse
//	@Failure		500	{object}	common.ErrorResponse
//	@Security		sessionAuth
//	@Router			/webhooks [get]
func (h *WebhookHandler) List(c *gin.Context) {
	userIDVal, ok := c.Get("user_id")
	if !ok {
		common.RespondUnauthorized(c)
		return
	}
	userID := userIDVal.(uuid.UUID)

	hooks, err := h.svc.List(c.Request.Context(), userID)
	if err != nil {
		logger.Ctx(c.Request.Context(), h.log).Error("list webhooks failed", zap.Error(err))
		common.RespondUnexpectedError(c, err)
		return
	}
	resp := make([]webhookResponse, 0, len(hooks))
	for _, w := range hooks {
		resp = append(resp, webhookToResponse(w))
	}
	c.JSON(http.StatusOK, resp)
}

// Credentials godoc
//
//	@Summary		Токен верификации и секрет подписи для URL
//	@Description	Ничего не создаёт: оба значения выводятся из пары (пользователь, URL) и одинаковы при каждом запросе.
//	@Tags			webhooks
//	@Accept			json
//	@Produce		json
//	@Param			request	body		webhookURLRequest	true	"URL вебхука"
//	@Success		200		{object}	webhookCredentialsResponse
//	@Failure		400		{object}	common.ErrorResponse
//	@Failure		401		{object}	common.ErrorResponse
//	@Security		sessionAuth
//	@Router			/webhooks/credentials [post]
func (h *WebhookHandler) Credentials(c *gin.Context) {
	var req webhookURLRequest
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

	token, secret, err := h.svc.Credentials(userID, req.URL)
	if err != nil {
		h.respondErr(c, err)
		return
	}
	c.JSON(http.StatusOK, webhookCredentialsResponse{Token: token, Secret: secret})
}

// Verify godoc
//
//	@Summary		Проверить владение URL
//	@Description	Делает GET по указанному URL и ищет в ответе токен верификации. Ответ бинарный: причина отказа не раскрывается.
//	@Tags			webhooks
//	@Accept			json
//	@Produce		json
//	@Param			request	body		webhookURLRequest	true	"URL вебхука"
//	@Success		200		{object}	webhookVerifyResponse
//	@Failure		400		{object}	common.ErrorResponse
//	@Failure		401		{object}	common.ErrorResponse
//	@Security		sessionAuth
//	@Router			/webhooks/verify [post]
func (h *WebhookHandler) Verify(c *gin.Context) {
	var req webhookURLRequest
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

	verified, err := h.svc.Verify(c.Request.Context(), userID, req.URL)
	if err != nil {
		h.respondErr(c, err)
		return
	}
	c.JSON(http.StatusOK, webhookVerifyResponse{Verified: verified})
}

// Create godoc
//
//	@Summary		Создать вебхук
//	@Tags			webhooks
//	@Accept			json
//	@Produce		json
//	@Param			request	body		createWebhookRequest	true	"URL и события"
//	@Success		201		{object}	webhookResponse
//	@Failure		400		{object}	common.ErrorResponse
//	@Failure		401		{object}	common.ErrorResponse
//	@Failure		409		{object}	common.ErrorResponse
//	@Failure		412		{object}	common.ErrorResponse
//	@Failure		422		{object}	common.ErrorResponse
//	@Security		sessionAuth
//	@Router			/webhooks [post]
func (h *WebhookHandler) Create(c *gin.Context) {
	var req createWebhookRequest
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

	w, err := h.svc.Create(c.Request.Context(), userID, req.URL, req.Events)
	if err != nil {
		h.respondErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, webhookToResponse(w))
}

// ToggleStatus godoc
//
//	@Summary		Поставить вебхук на паузу или снять с неё
//	@Tags			webhooks
//	@Accept			json
//	@Param			id		path	string						true	"UUID вебхука"
//	@Param			request	body	toggleWebhookStatusRequest	true	"Новый статус"
//	@Success		204
//	@Failure		400	{object}	common.ErrorResponse
//	@Failure		401	{object}	common.ErrorResponse
//	@Failure		500	{object}	common.ErrorResponse
//	@Security		sessionAuth
//	@Router			/webhooks/{id} [patch]
func (h *WebhookHandler) ToggleStatus(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		common.RespondInvalidRequest(c, "invalid id format")
		return
	}
	var req toggleWebhookStatusRequest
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

	if err := h.svc.SetActive(c.Request.Context(), id, userID, req.IsActive); err != nil {
		logger.Ctx(c.Request.Context(), h.log).Error("toggle webhook status failed", zap.String("id", id.String()), zap.Error(err))
		common.RespondUnexpectedError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// Delete godoc
//
//	@Summary		Удалить вебхук
//	@Tags			webhooks
//	@Param			id	path	string	true	"UUID вебхука"
//	@Success		204
//	@Failure		400	{object}	common.ErrorResponse
//	@Failure		401	{object}	common.ErrorResponse
//	@Failure		500	{object}	common.ErrorResponse
//	@Security		sessionAuth
//	@Router			/webhooks/{id} [delete]
func (h *WebhookHandler) Delete(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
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
		logger.Ctx(c.Request.Context(), h.log).Error("delete webhook failed", zap.String("id", id.String()), zap.Error(err))
		common.RespondUnexpectedError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

type updateWebhookEventsRequest struct {
	Events []string `json:"events" binding:"required"`
}

// UpdateEvents godoc
//
// @Summary Изменить события вебхука
// @Description Обновляет непустой список событий. URL и статус не меняются; неизвестные поля отклоняются. Уже поставленные доставки сохраняются.
// @Tags webhooks
// @Accept json
// @Produce json
// @Param id path string true "UUID вебхука"
// @Param request body updateWebhookEventsRequest true "Новый список событий"
// @Success 200 {object} webhookResponse
// @Failure 400 {object} common.ErrorResponse
// @Failure 401 {object} common.ErrorResponse
// @Failure 404 {object} common.ErrorResponse
// @Failure 503 {object} common.ErrorResponse
// @Security sessionAuth
// @Router /webhooks/{id}/events [put]
func (h *WebhookHandler) UpdateEvents(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		common.RespondInvalidRequest(c, "invalid id format")
		return
	}
	var req updateWebhookEventsRequest
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		common.RespondInvalidRequest(c, err.Error())
		return
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		common.RespondInvalidRequest(c, "expected a single JSON object")
		return
	}
	userIDVal, ok := c.Get("user_id")
	if !ok {
		common.RespondUnauthorized(c)
		return
	}
	w, err := h.svc.UpdateEvents(c.Request.Context(), id, userIDVal.(uuid.UUID), req.Events)
	if errors.Is(err, apperr.ErrWebhookNotFound) {
		c.JSON(http.StatusNotFound, common.ErrorResponse{Error: err.Error()})
		return
	}
	if err != nil {
		h.respondErr(c, err)
		return
	}
	c.JSON(http.StatusOK, webhookToResponse(w))
}
