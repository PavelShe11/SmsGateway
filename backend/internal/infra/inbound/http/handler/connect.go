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

type ConnectDeviceService interface {
	BindDeviceByID(ctx context.Context, bindingID uuid.UUID, name, androidID string) (*entity.Device, string, []uuid.UUID, error)
}

// ConnectSmsDispatcher — тот же интерфейс по роли, что DeviceSmsDispatcher в
// handler/devices.go (триггеры 4-5): координация сервисов одного слоя остаётся на этаже
// хендлера. Отдельный тип, а не переиспользование DeviceSmsDispatcher, — чтобы
// ConnectHandler не тянул зависимость на пакет, где тот объявлен, ради одного метода.
type ConnectSmsDispatcher interface {
	DispatchForUser(ctx context.Context, userID uuid.UUID)
}

type ConnectHandler struct {
	svc    ConnectDeviceService
	smsSvc ConnectSmsDispatcher
	apiURL string
	log    *zap.Logger
}

type connectRequest struct {
	Name      string `json:"name"`
	AndroidID string `json:"android_id"`
}

type connectResponse struct {
	DeviceID      string `json:"device_id"`
	ShortDeviceID string `json:"short_device_id"`
	DeviceToken   string `json:"device_token"`
	APIURL        string `json:"api_url"`
	UserID        string `json:"user_id"`
}

func NewConnectHandler(svc ConnectDeviceService, smsSvc ConnectSmsDispatcher, apiURL string, log *zap.Logger) *ConnectHandler {
	return &ConnectHandler{svc: svc, smsSvc: smsSvc, apiURL: apiURL, log: log.Named("connect-handler")}
}

// Handle godoc
//
//	@Summary	Подключение устройства по ссылке
//	@Tags		connect
//	@Accept		json
//	@Produce	json
//	@Param		id		path		string			true	"UUID ссылки для подключения"
//	@Param		request	body		connectRequest	true	"Данные устройства"
//	@Success	200		{object}	connectResponse
//	@Failure	400		{object}	common.ErrorResponse
//	@Failure	404		{object}	common.ErrorResponse
//	@Router		/connect/{id} [post]
func (h *ConnectHandler) Handle(c *gin.Context) {
	bindingID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id format"})
		return
	}

	var req connectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.RespondInvalidRequest(c, err.Error())
		return
	}
	if req.Name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}

	device, plainToken, staleOwners, err := h.svc.BindDeviceByID(c.Request.Context(), bindingID, req.Name, req.AndroidID)
	if err != nil {
		if errors.Is(err, apperr.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "connect link not found or expired"})
			return
		}
		if errors.Is(err, apperr.ErrDeviceBoundToAnotherAccount) {
			c.JSON(http.StatusConflict, gin.H{"error": "device is already bound to another account; unbind it first"})
			return
		}
		logger.Ctx(c.Request.Context(), h.log).Error("bind device by id failed", zap.Error(err))
		common.RespondUnexpectedError(c, err)
		return
	}

	// Триггер 6a (docs/sms-dispatch-design.md §5, §19) — условно: staleOwners пуст в
	// подавляющем большинстве биндов (новое устройство или переустановка тем же
	// аккаунтом), проход по чужому аккаунту не идёт вовсе, и это ожидаемо.
	for _, ownerID := range staleOwners {
		h.smsSvc.DispatchForUser(c.Request.Context(), ownerID)
	}

	userID := ""
	if device.UserID != nil {
		userID = device.UserID.String()
	}
	c.JSON(http.StatusOK, connectResponse{
		DeviceID:      device.ID.String(),
		ShortDeviceID: device.ShortID,
		DeviceToken:   plainToken,
		APIURL:        h.apiURL,
		UserID:        userID,
	})
}
