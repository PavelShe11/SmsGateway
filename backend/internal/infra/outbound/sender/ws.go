package sender

import (
	"context"
	"encoding/json"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common/controller"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common/metrics"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
)

func marshalEvent(event string, data any) ([]byte, error) {
	payload, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	return json.Marshal(controller.Message{Event: event, Data: payload})
}

// Ws — outbound-адаптер: реализует всё, что бизнес-логика хочет
// отправить устройству, переводя это в байты через WsController. Не хранит
// состояние соединений сам, не знает про входящие события.
type Ws struct {
	controller *controller.Ws
	log        *zap.Logger
}

func NewWs(controller *controller.Ws, log *zap.Logger) *Ws {
	return &Ws{controller: controller, log: log.Named("ws-sender")}
}

// SendReconnectCommand просит агента разорвать соединение — дальше он встанет
// заново собственным реконнектом, возможно уже на другом инстансе. Перезапуска
// процесса здесь нет и никогда не было, поэтому и имя не про рестарт.
func (s *Ws) SendReconnectCommand(deviceID uuid.UUID) bool {
	payload, err := marshalEvent("command:reconnect", nil)
	if err != nil {
		s.log.Error("marshal command:reconnect failed", zap.Error(err))
		return false
	}
	if err := s.controller.Write(deviceID, payload); err != nil {
		s.log.Warn("write command:reconnect failed", zap.String("device_id", deviceID.String()), zap.Error(err))
		return false
	}
	return true
}

var tracer = otel.Tracer("github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/sender")

func (s *Ws) SendSmsTask(ctx context.Context, deviceID, connID uuid.UUID, sms *entity.Sms) error {
	// sms_id — атрибут, по которому в Tempo находится весь путь SMS.
	_, span := tracer.Start(ctx, "ws.send task:send_sms", trace.WithAttributes(
		attribute.String("sms_id", sms.ID.String()),
		attribute.String("device_id", deviceID.String()),
	))
	defer span.End()

	toSim := int32(-2)
	if sms.ToSimSlot != nil {
		toSim = *sms.ToSimSlot
	}
	simID := ""
	if sms.RequestedSimID != nil {
		simID = sms.RequestedSimID.String()
	}

	payload, err := marshalEvent("task:send_sms", map[string]any{
		"sms_id":                     sms.ID.String(),
		"message":                    sms.Message,
		"correspondent_phone_number": sms.CorrespondentPhoneNumber,
		"to_sim":                     toSim,
		"sim_id":                     simID,
	})
	if err != nil {
		return err
	}
	if err := s.controller.WriteTask(deviceID, connID, payload); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "ws write failed")
		return err
	}
	metrics.SmsSocketLatency.Observe(time.Since(sms.CreatedAt).Seconds())
	return nil
}

func (s *Ws) SendConfig(deviceID, userID uuid.UUID, panelURL, version, name string, queueCapacity int32) {
	payload, err := marshalEvent("server:config", map[string]any{
		"panel_url":      panelURL,
		"version":        version,
		"user_id":        userID.String(),
		"name":           name,
		"queue_capacity": queueCapacity,
	})
	if err != nil {
		s.log.Error("marshal server:config failed", zap.Error(err))
		return
	}
	if err := s.controller.Write(deviceID, payload); err != nil {
		s.log.Warn("send server:config failed", zap.String("device_id", deviceID.String()), zap.Error(err))
	}
}

func (s *Ws) SendDeviceState(deviceID uuid.UUID, isActive bool) {
	payload, err := marshalEvent("server:device_state", map[string]any{
		"is_active": isActive,
	})
	if err != nil {
		s.log.Error("marshal server:device_state failed", zap.Error(err))
		return
	}
	if err := s.controller.Write(deviceID, payload); err != nil {
		s.log.Warn("send server:device_state failed", zap.String("device_id", deviceID.String()), zap.Error(err))
	}
}
