package handler

import (
	"context"
	"github.com/PavelShe11/SmsGateway/backend/utils/logger"
	"net/http"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type ApiKeyServiceInterface interface {
	ListApiKeys(ctx context.Context, userID uuid.UUID) ([]*entity.ApiKey, error)
	CreateApiKey(ctx context.Context, userID uuid.UUID, name string) (*entity.ApiKey, string, error)
	SetActive(ctx context.Context, id, userID uuid.UUID, isActive bool) error
	Delete(ctx context.Context, id, userID uuid.UUID) error
}

type ApiKeyHandler struct {
	svc ApiKeyServiceInterface
	log *zap.Logger
}

func NewApiKeyHandler(svc ApiKeyServiceInterface, log *zap.Logger) *ApiKeyHandler {
	return &ApiKeyHandler{svc: svc, log: log.Named("api-key-handler")}
}

// ── Request / Response structs ────────────────────────────────────────────────

type createApiKeyRequest struct {
	Name string `json:"name" binding:"required"`
}

type toggleApiKeyStatusRequest struct {
	IsActive bool `json:"is_active"`
}

type apiKeyResponse struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	IsActive   bool   `json:"is_active"`
	CreatedAt  int64  `json:"created_at"`
	// Приблизительный Unix timestamp использования; обновляется по обращениям не чаще раза в четыре часа, null если отметка ещё не записана.
	LastUsedAt *int64 `json:"last_used_at"`
}

type createApiKeyResponse struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Key       string `json:"key"`
	CreatedAt int64  `json:"created_at"`
}

func apiKeyToResponse(k *entity.ApiKey) apiKeyResponse {
	r := apiKeyResponse{
		ID:        k.ID.String(),
		Name:      k.Name,
		IsActive:  k.IsActive,
		CreatedAt: k.CreatedAt.Unix(),
	}
	if k.LastUsedAt != nil {
		ts := k.LastUsedAt.Unix()
		r.LastUsedAt = &ts
	}
	return r
}

// ── Handlers ──────────────────────────────────────────────────────────────────

// List godoc
//
//	@Summary		Список API-ключей
//	@Tags			api-keys
//	@Produce		json
//	@Success		200	{array}		apiKeyResponse
//	@Failure		401	{object}	common.ErrorResponse
//	@Failure		500	{object}	common.ErrorResponse
//	@Security		sessionAuth
//	@Router			/api-keys [get]
func (h *ApiKeyHandler) List(c *gin.Context) {
	userIDVal, ok := c.Get("user_id")
	if !ok {
		common.RespondUnauthorized(c)
		return
	}
	userID := userIDVal.(uuid.UUID)

	keys, err := h.svc.ListApiKeys(c.Request.Context(), userID)
	if err != nil {
		logger.Ctx(c.Request.Context(), h.log).Error("list api keys failed", zap.Error(err))
		common.RespondUnexpectedError(c, err)
		return
	}

	resp := make([]apiKeyResponse, 0, len(keys))
	for _, k := range keys {
		resp = append(resp, apiKeyToResponse(k))
	}
	c.JSON(http.StatusOK, resp)
}

// Create godoc
//
//	@Summary		Создать API-ключ
//	@Tags			api-keys
//	@Accept			json
//	@Produce		json
//	@Param			request	body		createApiKeyRequest		true	"Название ключа"
//	@Success		201		{object}	createApiKeyResponse
//	@Failure		400		{object}	common.ErrorResponse
//	@Failure		401		{object}	common.ErrorResponse
//	@Failure		500		{object}	common.ErrorResponse
//	@Security		sessionAuth
//	@Router			/api-keys [post]
func (h *ApiKeyHandler) Create(c *gin.Context) {
	var req createApiKeyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.Ctx(c.Request.Context(), h.log).Warn("invalid create-api-key request", zap.Error(err))
		common.RespondInvalidRequest(c, err.Error())
		return
	}

	userIDVal, ok := c.Get("user_id")
	if !ok {
		common.RespondUnauthorized(c)
		return
	}
	userID := userIDVal.(uuid.UUID)

	key, plainKey, err := h.svc.CreateApiKey(c.Request.Context(), userID, req.Name)
	if err != nil {
		logger.Ctx(c.Request.Context(), h.log).Error("create api key failed", zap.Error(err))
		common.RespondUnexpectedError(c, err)
		return
	}

	c.JSON(http.StatusCreated, createApiKeyResponse{
		ID:        key.ID.String(),
		Name:      key.Name,
		Key:       plainKey,
		CreatedAt: key.CreatedAt.Unix(),
	})
}

// ToggleStatus godoc
//
//	@Summary		Переключить статус API-ключа
//	@Tags			api-keys
//	@Accept			json
//	@Param			id		path	string						true	"UUID ключа"
//	@Param			request	body	toggleApiKeyStatusRequest	true	"Новый статус"
//	@Success		204
//	@Failure		400	{object}	common.ErrorResponse
//	@Failure		401	{object}	common.ErrorResponse
//	@Failure		500	{object}	common.ErrorResponse
//	@Security		sessionAuth
//	@Router			/api-keys/{id} [patch]
func (h *ApiKeyHandler) ToggleStatus(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		common.RespondInvalidRequest(c, "invalid id format")
		return
	}

	var req toggleApiKeyStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.Ctx(c.Request.Context(), h.log).Warn("invalid toggle-status request", zap.Error(err))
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
		logger.Ctx(c.Request.Context(), h.log).Error("toggle api key status failed", zap.String("id", id.String()), zap.Error(err))
		common.RespondUnexpectedError(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}

// Delete godoc
//
//	@Summary		Удалить API-ключ
//	@Tags			api-keys
//	@Param			id	path	string	true	"UUID ключа"
//	@Success		204
//	@Failure		400	{object}	common.ErrorResponse
//	@Failure		401	{object}	common.ErrorResponse
//	@Failure		500	{object}	common.ErrorResponse
//	@Security		sessionAuth
//	@Router			/api-keys/{id} [delete]
func (h *ApiKeyHandler) Delete(c *gin.Context) {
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
		logger.Ctx(c.Request.Context(), h.log).Error("delete api key failed", zap.String("id", id.String()), zap.Error(err))
		common.RespondUnexpectedError(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}
