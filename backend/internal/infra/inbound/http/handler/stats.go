package handler

import (
	"context"
	"github.com/PavelShe11/SmsGateway/backend/utils/logger"
	"net/http"
	"strconv"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common"
	"github.com/PavelShe11/SmsGateway/backend/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type StatsServiceInterface interface {
	OutgoingCounters(ctx context.Context, userID uuid.UUID, period string) (service.OutgoingCounters, error)
	IncomingCount(ctx context.Context, userID uuid.UUID, period string) (int64, error)
	Devices(ctx context.Context, userID uuid.UUID, limit int32) (service.DeviceStats, []*entity.Device, error)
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
	// UnbindStrategy — стратегия отвязки аккаунта (reassign, cancel, hold): панель показывает
	// Held при hold или пока held_backlog > 0.
	UnbindStrategy string `json:"unbind_strategy"`
}

type passedStatsResponse struct {
	Pending    int64 `json:"pending"`
	Processing int64 `json:"processing"`
	Sent       int64 `json:"sent"`
}

// dashboardOutgoingResponse — плитки исходящих SMS дашборда панели.
type dashboardOutgoingResponse struct {
	// Outgoing: у pending, processing и sent — сколько SMS в статусе сейчас; у терминальных —
	// сколько вошло в статус за период (из терминального не уходят).
	Outgoing outgoingStatsResponse `json:"outgoing"`
	// OutgoingPassed — сколько SMS вошло в нетерминальный статус за период.
	OutgoingPassed passedStatsResponse `json:"outgoing_passed"`
}

// dashboardIncomingResponse — плитка входящих SMS дашборда панели.
type dashboardIncomingResponse struct {
	// Incoming — сколько входящих SMS получено за период.
	Incoming int64 `json:"incoming"`
}

// dashboardDevicesResponse — часть дашборда «Устройства».
type dashboardDevicesResponse struct {
	Summary deviceStatsResponse `json:"summary"`
	// List — первые page_size телефонов в порядке дашборда: больше очередь — выше, при равной
	// очереди онлайн с меньшим зарядом — выше, офлайн — в конце.
	List []deviceResponse `json:"list"`
}

// OutgoingCounters godoc
//
//	@Summary		Счётчики исходящих SMS для дашборда панели
//	@Description	outgoing: у pending, processing и sent — сколько SMS в статусе сейчас, у терминальных статусов — сколько вошло в статус за период. outgoing_passed — сколько вошло за период в pending, processing и sent.
//	@Tags			dashboard
//	@Produce		json
//	@Param			period	query		string	false	"Период: 24h, 7d, 30d, all"
//	@Success		200		{object}	dashboardOutgoingResponse
//	@Failure		401		{object}	common.ErrorResponse
//	@Failure		500		{object}	common.ErrorResponse
//	@Security		sessionAuth
//	@Router			/dashboard/counters/outgoing [get]
func (h *StatsHandler) OutgoingCounters(c *gin.Context) {
	userIDVal, ok := c.Get("user_id")
	if !ok {
		common.RespondUnauthorized(c)
		return
	}
	userID := userIDVal.(uuid.UUID)

	r, err := h.svc.OutgoingCounters(c.Request.Context(), userID, statsPeriod(c))
	if err != nil {
		logger.Ctx(c.Request.Context(), h.log).Error("get dashboard outgoing counters failed", zap.Error(err))
		common.RespondUnexpectedError(c, err)
		return
	}

	c.JSON(http.StatusOK, dashboardOutgoingResponse{
		Outgoing: outgoingStatsResponse{
			Pending:       r.PendingNow,
			Processing:    r.ProcessingNow,
			Sent:          r.SentNow,
			Canceled:      r.Canceled,
			Delivered:     r.Delivered,
			SendError:     r.SendError,
			DeliveryError: r.DeliveryError,
		},
		OutgoingPassed: passedStatsResponse{
			Pending:    r.PendingPassed,
			Processing: r.ProcessingPassed,
			Sent:       r.SentPassed,
		},
	})
}

// IncomingCounters godoc
//
//	@Summary		Счётчик входящих SMS для дашборда панели
//	@Description	incoming — сколько входящих SMS получено за период.
//	@Tags			dashboard
//	@Produce		json
//	@Param			period	query		string	false	"Период: 24h, 7d, 30d, all"
//	@Success		200		{object}	dashboardIncomingResponse
//	@Failure		401		{object}	common.ErrorResponse
//	@Failure		500		{object}	common.ErrorResponse
//	@Security		sessionAuth
//	@Router			/dashboard/counters/incoming [get]
func (h *StatsHandler) IncomingCounters(c *gin.Context) {
	userIDVal, ok := c.Get("user_id")
	if !ok {
		common.RespondUnauthorized(c)
		return
	}
	userID := userIDVal.(uuid.UUID)

	n, err := h.svc.IncomingCount(c.Request.Context(), userID, statsPeriod(c))
	if err != nil {
		logger.Ctx(c.Request.Context(), h.log).Error("get dashboard incoming counter failed", zap.Error(err))
		common.RespondUnexpectedError(c, err)
		return
	}
	c.JSON(http.StatusOK, dashboardIncomingResponse{Incoming: n})
}

// Devices godoc
//
//	@Summary		Устройства для дашборда панели
//	@Description	Сводка устройств и первые page_size телефонов: больше очередь — выше, при равной очереди онлайн с меньшим зарядом — выше, офлайн — в конце. page_size=0 — только сводка (статус-бар панели).
//	@Tags			dashboard
//	@Produce		json
//	@Param			page_size	query		int	false	"Сколько телефонов вернуть, 0–100"	default(10)
//	@Success		200			{object}	dashboardDevicesResponse
//	@Failure		400			{object}	common.ErrorResponse
//	@Failure		401			{object}	common.ErrorResponse
//	@Failure		500			{object}	common.ErrorResponse
//	@Security		sessionAuth
//	@Router			/dashboard/devices [get]
func (h *StatsHandler) Devices(c *gin.Context) {
	userIDVal, ok := c.Get("user_id")
	if !ok {
		common.RespondUnauthorized(c)
		return
	}
	userID := userIDVal.(uuid.UUID)

	limit, ok := dashboardPageSize(c)
	if !ok {
		common.RespondInvalidRequest(c, "page_size must be 0..100")
		return
	}

	summary, devices, err := h.svc.Devices(c.Request.Context(), userID, limit)
	if err != nil {
		logger.Ctx(c.Request.Context(), h.log).Error("get dashboard devices failed", zap.Error(err))
		common.RespondUnexpectedError(c, err)
		return
	}

	list := make([]deviceResponse, 0, len(devices))
	for _, d := range devices {
		list = append(list, deviceToResponse(d))
	}
	c.JSON(http.StatusOK, dashboardDevicesResponse{Summary: deviceStatsToResponse(summary), List: list})
}

// dashboardPageSize — сколько телефонов вернуть дашборду: 0 — только сводка, по умолчанию 10.
func dashboardPageSize(c *gin.Context) (int32, bool) {
	raw := c.Query("page_size")
	if raw == "" {
		return 10, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 || n > 100 {
		return 0, false
	}
	return int32(n), true
}

func deviceStatsToResponse(d service.DeviceStats) deviceStatsResponse {
	resp := deviceStatsResponse{
		Total:          d.Total,
		Online:         d.Online,
		TotalQueue:     d.TotalQueue,
		TotalBacklog:   d.TotalBacklog,
		HeldBacklog:    d.HeldBacklog,
		UnbindStrategy: d.UnbindStrategy,
	}
	if mb := d.MinBattery; mb != nil {
		resp.MinBattery = &minBatteryResponse{DeviceID: mb.ID.String(), Name: mb.Name, Battery: mb.Battery}
	}
	return resp
}

// statsPeriod — период из query; неизвестный или пустой трактуется как 24h.
func statsPeriod(c *gin.Context) string {
	switch p := c.Query("period"); p {
	case "24h", "7d", "30d", "all":
		return p
	}
	return "24h"
}
