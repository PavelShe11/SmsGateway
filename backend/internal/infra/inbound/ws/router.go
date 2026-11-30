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
	Ready(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error
	UpdateHeartbeat(ctx context.Context, deviceID uuid.UUID, battery int32, isCharging bool, simList []entity.SimInfo, agentVersion, androidVersion *string) ([]uuid.UUID, error)
}

// SmsDispatcher — триггер 6b (docs/sms-dispatch-design.md §5): координация сервисов
// одного слоя (DeviceService/SmsService) остаётся на этаже входящего адаптера — здесь
// WS, симметрично DeviceSmsDispatcher в handler/devices.go для HTTP (триггеры 4-5).
type SmsDispatcher interface {
	DispatchForUser(ctx context.Context, userID uuid.UUID)
}

// Router регистрирует обработчики входящих WS-событий в WsController.On.
// Сам не читает, не пишет и не хранит состояние соединений — только держит
// обработчики, зависящие от бизнес-логики.
type Router struct {
	controller *controller.Ws
	deviceSvc  DeviceService
	smsSvc     SmsDispatcher
	log        *zap.Logger
}

func NewRouter(controller *controller.Ws, deviceSvc DeviceService, smsSvc SmsDispatcher, log *zap.Logger) *Router {
	r := &Router{controller: controller, deviceSvc: deviceSvc, smsSvc: smsSvc, log: log.Named("ws-router")}
	controller.On("device:heartbeat", r.handleHeartbeat)
	controller.On("device:ready", r.handleReady)
	return r
}

func (r *Router) handleHeartbeat(ctx context.Context, deviceID, connID uuid.UUID, data json.RawMessage) {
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
	staleOwners, err := r.deviceSvc.UpdateHeartbeat(ctx, deviceID, req.Battery, req.IsCharging, req.SimList, req.AgentVersion, req.AndroidVersion)
	if err != nil {
		r.log.Error("update heartbeat failed", zap.Error(err))
		return
	}
	// Триггер 6b — условно: staleOwners пуст на подавляющем большинстве heartbeat-циклов
	// (SIM уже числится за этим устройством с прошлого раза), и это ожидаемо.
	for _, ownerID := range staleOwners {
		r.smsSvc.DispatchForUser(ctx, ownerID)
	}
}

func (r *Router) handleReady(ctx context.Context, deviceID, connID uuid.UUID, data json.RawMessage) {
	userID, ok := r.controller.GetConnection(deviceID, connID)
	if !ok {
		return
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(data, &payload); err != nil || payload == nil || len(payload) != 0 {
		return
	}
	if err := r.deviceSvc.Ready(ctx, deviceID, userID, connID); err != nil {
		r.log.Error("device ready failed", zap.Error(err))
		r.controller.CloseConnection(deviceID, connID)
	}
}
