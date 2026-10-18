package handler

import (
	"context"
	"github.com/PavelShe11/SmsGateway/backend/utils/logger"
	"net/http"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common"
	"github.com/PavelShe11/SmsGateway/backend/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type StatsServiceInterface interface {
	Get(ctx context.Context, userID uuid.UUID, period string) (service.StatsResult, error)
}

type StatsHandler struct {
	svc StatsServiceInterface
	log *zap.Logger
}

func NewStatsHandler(svc StatsServiceInterface, log *zap.Logger) *StatsHandler {
	return &StatsHandler{svc: svc, log: log.Named("stats-handler")}
}

type outgoingStatsResponse struct {
	Pending       int64 `json:"pending"`
	Canceled      int64 `json:"canceled"`
	Processing    int64 `json:"processing"`
	Sent          int64 `json:"sent"`
	Delivered     int64 `json:"delivered"`
	SendError     int64 `json:"send_error"`
	DeliveryError int64 `json:"delivery_error"`
}

type minBatteryResponse struct {
	DeviceID string `json:"device_id"`
	Name     string `json:"name"`
	Battery  int32  `json:"battery"`
}

type deviceStatsResponse struct {
	Total        int32               `json:"total"`
	Online       int32               `json:"online"`
	TotalQueue   int32               `json:"total_queue"`
	TotalBacklog int32               `json:"total_backlog"`
	HeldBacklog  int32               `json:"held_backlog"`
	MinBattery   *minBatteryResponse `json:"min_battery"`
}

type statsResponse struct {
	Outgoing outgoingStatsResponse `json:"outgoing"`
	Incoming struct {
		Count int64 `json:"count"`
	} `json:"incoming"`
	Devices deviceStatsResponse `json:"devices"`
}

// Get godoc
//
//	@Summary	Статистика для дашборда
//	@Tags		stats
//	@Produce	json
//	@Param		period	query		string	false	"Период: 24h, 7d, 30d, all"
//	@Success	200		{object}	statsResponse
//	@Failure	401		{object}	common.ErrorResponse
//	@Failure	500		{object}	common.ErrorResponse
//	@Security	sessionAuth
//	@Security	apiKeyAuth
//	@Router		/stats [get]
func (h *StatsHandler) Get(c *gin.Context) {
	period := c.DefaultQuery("period", "24h")
	switch period {
	case "24h", "7d", "30d", "all":
	default:
		period = "24h"
	}

	userIDVal, ok := c.Get("user_id")
	if !ok {
		common.RespondUnauthorized(c)
		return
	}
	userID := userIDVal.(uuid.UUID)

	result, err := h.svc.Get(c.Request.Context(), userID, period)
	if err != nil {
		logger.Ctx(c.Request.Context(), h.log).Error("get stats failed", zap.Error(err))
		common.RespondUnexpectedError(c, err)
		return
	}

	resp := statsResponse{
		Outgoing: outgoingStatsResponse{
			Pending:       result.Outgoing.Pending,
			Canceled:      result.Outgoing.Canceled,
			Processing:    result.Outgoing.Processing,
			Sent:          result.Outgoing.Sent,
			Delivered:     result.Outgoing.Delivered,
			SendError:     result.Outgoing.SendError,
			DeliveryError: result.Outgoing.DeliveryError,
		},
		Devices: deviceStatsResponse{
			Total:        result.Devices.Total,
			Online:       result.Devices.Online,
			TotalQueue:   result.Devices.TotalQueue,
			TotalBacklog: result.Devices.TotalBacklog,
			HeldBacklog:  result.Devices.HeldBacklog,
		},
	}
	resp.Incoming.Count = result.IncomingCount

	if result.Devices.MinBattery != nil {
		mb := result.Devices.MinBattery
		resp.Devices.MinBattery = &minBatteryResponse{
			DeviceID: mb.ID.String(),
			Name:     mb.Name,
			Battery:  mb.Battery,
		}
	}

	c.JSON(http.StatusOK, resp)
}
