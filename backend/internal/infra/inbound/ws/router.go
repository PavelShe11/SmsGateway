package ws

import (
	"context"
	"encoding/json"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common/controller"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type DeviceService interface {
	UpdateHeartbeat(ctx context.Context, deviceID uuid.UUID, battery int32, isCharging bool, simList []entity.SimInfo, agentVersion, androidVersion *string) error
}

// Router регистрирует обработчики входящих WS-событий в WsController.On.
// Сам не читает, не пишет и не хранит состояние соединений — только держит
// обработчики, зависящие от бизнес-логики.
type Router struct {
	deviceSvc DeviceService
	log       *zap.Logger
}

func NewRouter(controller *controller.Ws, deviceSvc DeviceService, log *zap.Logger) *Router {
	r := &Router{deviceSvc: deviceSvc, log: log.Named("ws-router")}
	controller.On("device:heartbeat", r.handleHeartbeat)
	return r
}

func (r *Router) handleHeartbeat(ctx context.Context, deviceID uuid.UUID, data json.RawMessage) {
	var req struct {
		Battery        int32            `json:"battery"`
		IsCharging     bool             `json:"is_charging"`
		SimList        []entity.SimInfo `json:"sim_list"`
		AgentVersion   *string          `json:"agent_version"`
		AndroidVersion *string          `json:"android_version"`
	}
	if err := json.Unmarshal(data, &req); err != nil {
		r.log.Warn("invalid heartbeat payload", zap.Error(err))
		return
	}
	if err := r.deviceSvc.UpdateHeartbeat(ctx, deviceID, req.Battery, req.IsCharging, req.SimList, req.AgentVersion, req.AndroidVersion); err != nil {
		r.log.Error("update heartbeat failed", zap.Error(err))
	}
}
