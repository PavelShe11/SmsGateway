package signal

import (
	"context"
	"encoding/json"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common/metrics"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common/telemetry"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres"
	"github.com/PavelShe11/SmsGateway/backend/internal/service"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// Disconnector и Reconnector — уже существующие методы controller.Ws и sender.Ws,
// сузённые до того, что нужно роутеру.
type Disconnector interface {
	Kick(deviceID uuid.UUID)
}

type Reconnector interface {
	SendReconnectCommand(deviceID uuid.UUID) bool
}

// DeliveryScheduler — часть service.DispatchService, нужная роутеру для исполнения
// сигнала dispatch. Сигнал превращается в заявку в очередь доставки, а не исполняется в
// горутине слушателя: число одновременных доставок ограничивает пул очереди.
type DeliveryScheduler interface {
	ScheduleDelivery(ctx context.Context, deviceID uuid.UUID)
}

// DeviceConfigPusher — часть service.DeviceService, нужная роутеру для исполнения
// сигнала config.
type DeviceConfigPusher interface {
	PushConfig(ctx context.Context, deviceID uuid.UUID)
}

// RouterDeps — зависимости роутера. Структурой, а не позиционными аргументами:
// исполнителей четыре, и все они однотипны с точки зрения компилятора.
type RouterDeps struct {
	Hub        Disconnector
	Sender     Reconnector
	Deliveries DeliveryScheduler
	Devices    DeviceConfigPusher
	Log        *zap.Logger
}

// Router выбирает исполнителя по виду сигнала и больше ничего не делает: ни
// решений, ни походов в БД. Проверку «моё ли это устройство» делает сам
// исполнитель — Kick и SendReconnectCommand уже являются no-op для чужого сокета.
type Router struct {
	hub        Disconnector
	sender     Reconnector
	deliveries DeliveryScheduler
	devices    DeviceConfigPusher
	log        *zap.Logger
}

func NewRouter(d RouterDeps) *Router {
	return &Router{
		hub:        d.Hub,
		sender:     d.Sender,
		deliveries: d.Deliveries,
		devices:    d.Devices,
		log:        d.Log.Named("signal-router"),
	}
}

func (r *Router) Handle(ctx context.Context, payload []byte) {
	var p postgres.SignalPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		r.log.Warn("invalid signal payload", zap.String("payload", string(payload)), zap.Error(err))
		return
	}
	metrics.SignalsReceived.WithLabelValues(p.Kind).Inc()
	ctx = telemetry.WithTraceParent(ctx, p.TraceParent)

	switch p.Kind {
	case service.SignalKick:
		r.hub.Kick(p.DeviceID)
	case service.SignalReconnect:
		r.sender.SendReconnectCommand(p.DeviceID)
	case service.SignalDispatch:
		r.deliveries.ScheduleDelivery(ctx, p.DeviceID)
	case service.SignalConfig:
		r.devices.PushConfig(ctx, p.DeviceID)
	default:
		r.log.Warn("unknown signal kind", zap.String("kind", p.Kind))
	}
}
