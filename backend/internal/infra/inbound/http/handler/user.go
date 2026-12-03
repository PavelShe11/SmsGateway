package handler

import (
	"context"
	"errors"
	"github.com/PavelShe11/SmsGateway/backend/utils/logger"
	"net/http"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type UserServiceInterface interface {
	GetUnbindStrategy(ctx context.Context, userID uuid.UUID) (string, error)
	UpdateUnbindStrategy(ctx context.Context, userID uuid.UUID, strategy string) error
	GetBalancerStrategy(ctx context.Context, userID uuid.UUID) (string, error)
	UpdateBalancerStrategy(ctx context.Context, userID uuid.UUID, strategy string) error
	GetDeviceDefaults(ctx context.Context, userID uuid.UUID) (entity.DeviceDefaults, error)
	UpdateDeviceDefaults(ctx context.Context, userID uuid.UUID, d entity.DeviceDefaults) error
	GetHoldDegradeToReassign(ctx context.Context, userID uuid.UUID) (bool, error)
	UpdateHoldDegradeToReassign(ctx context.Context, userID uuid.UUID, enabled bool) error
}

type UserHandler struct {
	svc UserServiceInterface
	log *zap.Logger
}

func NewUserHandler(svc UserServiceInterface, log *zap.Logger) *UserHandler {
	return &UserHandler{svc: svc, log: log.Named("user-handler")}
}

type deviceDefaultsPayload struct {
	IsActive       bool  `json:"is_active"`
	QueueCapacity  int32 `json:"queue_capacity"`
	BalancerWeight int32 `json:"balancer_weight"`
}

type userSettingsResponse struct {
	UnbindPendingSmsStrategy string                `json:"unbind_pending_sms_strategy"`
	BalancerStrategy         string                `json:"balancer_strategy"`
	DeviceDefaults           deviceDefaultsPayload `json:"device_defaults"`
	HoldDegradeToReassign    bool                  `json:"hold_degrade_to_reassign"`
}

type updateUnbindStrategyRequest struct {
	Strategy string `json:"strategy" binding:"required"`
}

type updateBalancerStrategyRequest struct {
	Strategy string `json:"strategy" binding:"required"`
}

type updateHoldDegradeToReassignRequest struct {
	Enabled bool `json:"enabled"`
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
	userIDVal, ok := c.Get("user_id")
	if !ok {
		common.RespondUnauthorized(c)
		return
	}
	userID := userIDVal.(uuid.UUID)
	strategy, err := h.svc.GetUnbindStrategy(c.Request.Context(), userID)
	if err != nil {
		logger.Ctx(c.Request.Context(), h.log).Error("get user settings failed", zap.Error(err))
		common.RespondUnexpectedError(c, err)
		return
	}
	balancerStrategy, err := h.svc.GetBalancerStrategy(c.Request.Context(), userID)
	if err != nil {
		logger.Ctx(c.Request.Context(), h.log).Error("get user settings failed", zap.Error(err))
		common.RespondUnexpectedError(c, err)
		return
	}
	defaults, err := h.svc.GetDeviceDefaults(c.Request.Context(), userID)
	if err != nil {
		logger.Ctx(c.Request.Context(), h.log).Error("get user settings failed", zap.Error(err))
		common.RespondUnexpectedError(c, err)
		return
	}
	holdDegrade, err := h.svc.GetHoldDegradeToReassign(c.Request.Context(), userID)
	if err != nil {
		logger.Ctx(c.Request.Context(), h.log).Error("get user settings failed", zap.Error(err))
		common.RespondUnexpectedError(c, err)
		return
	}
	c.JSON(http.StatusOK, userSettingsResponse{
		UnbindPendingSmsStrategy: strategy,
		BalancerStrategy:         balancerStrategy,
		DeviceDefaults: deviceDefaultsPayload{
			IsActive:       defaults.IsActive,
			QueueCapacity:  defaults.QueueCapacity,
			BalancerWeight: defaults.BalancerWeight,
		},
		HoldDegradeToReassign: holdDegrade,
	})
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
	userIDVal, ok := c.Get("user_id")
	if !ok {
		common.RespondUnauthorized(c)
		return
	}
	userID := userIDVal.(uuid.UUID)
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
		logger.Ctx(c.Request.Context(), h.log).Error("update unbind strategy failed", zap.Error(err))
		common.RespondUnexpectedError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// UpdateBalancerStrategy godoc
//
//	@Summary	Изменить стратегию балансировки SMS между устройствами
//	@Tags		users
//	@Accept		json
//	@Param		request	body	updateBalancerStrategyRequest	true	"random|least_loaded|round_robin|weighted_round_robin|smooth_weighted_round_robin"
//	@Success	204
//	@Failure	400	{object}	common.ErrorResponse
//	@Failure	401	{object}	common.ErrorResponse
//	@Failure	500	{object}	common.ErrorResponse
//	@Security	sessionAuth
//	@Security	apiKeyAuth
//	@Router		/users/me/balancer-strategy [patch]
func (h *UserHandler) UpdateBalancerStrategy(c *gin.Context) {
	userIDVal, ok := c.Get("user_id")
	if !ok {
		common.RespondUnauthorized(c)
		return
	}
	userID := userIDVal.(uuid.UUID)
	var req updateBalancerStrategyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.RespondInvalidRequest(c, err.Error())
		return
	}
	if err := h.svc.UpdateBalancerStrategy(c.Request.Context(), userID, req.Strategy); err != nil {
		if errors.Is(err, apperr.ErrInvalidBalancerStrategy) {
			common.RespondInvalidRequest(c, "invalid strategy, valid values: random, least_loaded, round_robin, weighted_round_robin, smooth_weighted_round_robin")
			return
		}
		logger.Ctx(c.Request.Context(), h.log).Error("update balancer strategy failed", zap.Error(err))
		common.RespondUnexpectedError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// UpdateDeviceDefaults godoc
//
//	@Summary	Изменить настройки по умолчанию для новых устройств
//	@Tags		users
//	@Accept		json
//	@Param		request	body	deviceDefaultsPayload	true	"Слепок настроек нового устройства"
//	@Success	204
//	@Failure	400	{object}	common.ErrorResponse
//	@Failure	401	{object}	common.ErrorResponse
//	@Failure	500	{object}	common.ErrorResponse
//	@Security	sessionAuth
//	@Security	apiKeyAuth
//	@Router		/users/me/device-defaults [patch]
func (h *UserHandler) UpdateDeviceDefaults(c *gin.Context) {
	userIDVal, ok := c.Get("user_id")
	if !ok {
		common.RespondUnauthorized(c)
		return
	}
	userID := userIDVal.(uuid.UUID)
	var req deviceDefaultsPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		common.RespondInvalidRequest(c, err.Error())
		return
	}
	err := h.svc.UpdateDeviceDefaults(c.Request.Context(), userID, entity.DeviceDefaults{
		IsActive:       req.IsActive,
		QueueCapacity:  req.QueueCapacity,
		BalancerWeight: req.BalancerWeight,
	})
	if err != nil {
		if errors.Is(err, apperr.ErrInvalidQueueCapacity) || errors.Is(err, apperr.ErrInvalidBalancerWeight) {
			common.RespondInvalidRequest(c, err.Error())
			return
		}
		logger.Ctx(c.Request.Context(), h.log).Error("update device defaults failed", zap.Error(err))
		common.RespondUnexpectedError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// UpdateHoldDegradeToReassign godoc
//
//	@Summary	Тоггл: деградировать ли hold до reassign, если SIM ушла другому аккаунту
//	@Tags		users
//	@Accept		json
//	@Param		request	body	updateHoldDegradeToReassignRequest	true	"enabled"
//	@Success	204
//	@Failure	400	{object}	common.ErrorResponse
//	@Failure	401	{object}	common.ErrorResponse
//	@Failure	500	{object}	common.ErrorResponse
//	@Security	sessionAuth
//	@Security	apiKeyAuth
//	@Router		/users/me/hold-degrade-to-reassign [patch]
func (h *UserHandler) UpdateHoldDegradeToReassign(c *gin.Context) {
	userIDVal, ok := c.Get("user_id")
	if !ok {
		common.RespondUnauthorized(c)
		return
	}
	userID := userIDVal.(uuid.UUID)
	var req updateHoldDegradeToReassignRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.RespondInvalidRequest(c, err.Error())
		return
	}
	if err := h.svc.UpdateHoldDegradeToReassign(c.Request.Context(), userID, req.Enabled); err != nil {
		logger.Ctx(c.Request.Context(), h.log).Error("update hold degrade toggle failed", zap.Error(err))
		common.RespondUnexpectedError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
