package handler

import (
	"context"
	"errors"
	"net/http"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type UserServiceInterface interface {
	GetUnbindStrategy(ctx context.Context, userID uuid.UUID) (string, error)
	UpdateUnbindStrategy(ctx context.Context, userID uuid.UUID, strategy string) error
}

type UserHandler struct {
	svc UserServiceInterface
	log *zap.Logger
}

func NewUserHandler(svc UserServiceInterface, log *zap.Logger) *UserHandler {
	return &UserHandler{svc: svc, log: log.Named("user-handler")}
}

type userSettingsResponse struct {
	UnbindPendingSmsStrategy string `json:"unbind_pending_sms_strategy"`
}

type updateUnbindStrategyRequest struct {
	Strategy string `json:"strategy" binding:"required"`
}

// GetSettings godoc
//
//	@Summary	Настройки пользователя
//	@Tags		users
//	@Produce	json
//	@Success	200	{object}	userSettingsResponse
//	@Failure	401	{object}	common.ErrorResponse
//	@Failure	500	{object}	common.ErrorResponse
//	@Security	sessionAuth
//	@Security	apiKeyAuth
//	@Router		/users/me/settings [get]
func (h *UserHandler) GetSettings(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	strategy, err := h.svc.GetUnbindStrategy(c.Request.Context(), userID)
	if err != nil {
		h.log.Error("get user settings failed", zap.Error(err))
		common.RespondInternalError(c)
		return
	}
	c.JSON(http.StatusOK, userSettingsResponse{UnbindPendingSmsStrategy: strategy})
}

// UpdateUnbindStrategy godoc
//
//	@Summary	Изменить стратегию для pending SMS при отвязке устройства
//	@Tags		users
//	@Accept		json
//	@Param		request	body	updateUnbindStrategyRequest	true	"reassign|cancel|hold"
//	@Success	204
//	@Failure	400	{object}	common.ErrorResponse
//	@Failure	401	{object}	common.ErrorResponse
//	@Failure	500	{object}	common.ErrorResponse
//	@Security	sessionAuth
//	@Security	apiKeyAuth
//	@Router		/users/me/unbind-strategy [patch]
func (h *UserHandler) UpdateUnbindStrategy(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	var req updateUnbindStrategyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.RespondInvalidRequest(c, err.Error())
		return
	}
	if err := h.svc.UpdateUnbindStrategy(c.Request.Context(), userID, req.Strategy); err != nil {
		if errors.Is(err, apperr.ErrInvalidUnbindStrategy) {
			common.RespondInvalidRequest(c, "invalid strategy, valid values: reassign, cancel, hold")
			return
		}
		h.log.Error("update unbind strategy failed", zap.Error(err))
		common.RespondInternalError(c)
		return
	}
	c.Status(http.StatusNoContent)
}
