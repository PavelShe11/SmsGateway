package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/PavelShe11/SmsGateway/backend/internal/service"
	"github.com/google/uuid"
)

// WebhookEnqueuer кладёт событие в очередь доставки и попутно отвечает за форму
// тела вебхука.
//
// Тело обязано совпадать с REST-ответом по той же сущности (handler.smsResponse,
// handler.deviceResponse): это единственная причина, по которой в Swagger не
// заводится отдельная схема на вебхуки. handler-пакет сюда импортировать нельзя
// (направление зависимостей не то), поэтому совпадение полей — на совести автора
// правки, а не контрактного теста.
type WebhookEnqueuer struct{ q *sqlcdb.Queries }

func NewWebhookEnqueuer(db sqlcdb.DBTX) *WebhookEnqueuer {
	return &WebhookEnqueuer{q: sqlcdb.New(db)}
}

func (e *WebhookEnqueuer) EnqueueSms(ctx context.Context, userID uuid.UUID, event string, sms *entity.Sms) error {
	payload, err := json.Marshal(smsPayload(sms))
	if err != nil {
		return err
	}
	// sms:status — единственное событие, приходящее по одной сущности повторно:
	// следующий статус делает предыдущий неактуальным, и недоставленная строка с ним
	// не должна уехать вслед за более свежей. Остальные события одноразовые.
	if event == service.WebhookEventSmsStatus {
		return WrapUnavailable(e.q.EnqueueSmsStatusDeliveries(ctx, sqlcdb.EnqueueSmsStatusDeliveriesParams{
			UserID:  userID,
			SmsID:   sms.ID.String(),
			Payload: payload,
		}))
	}
	return e.enqueue(ctx, userID, event, payload)
}

func (e *WebhookEnqueuer) EnqueueDevice(ctx context.Context, userID uuid.UUID, event string, device *entity.Device) error {
	payload, err := json.Marshal(devicePayload(device))
	if err != nil {
		return err
	}
	return e.enqueue(ctx, userID, event, payload)
}

func (e *WebhookEnqueuer) enqueue(ctx context.Context, userID uuid.UUID, event string, payload []byte) error {
	return WrapUnavailable(e.q.EnqueueWebhookDeliveries(ctx, sqlcdb.EnqueueWebhookDeliveriesParams{
		UserID:  userID,
		Event:   event,
		Payload: payload,
	}))
}

// putIfNotNil/putUUIDIfNotNil — omitempty для map[string]any: nil-поле не попадает
// в JSON вовсе, как и указатель с omitempty в structs.
func putIfNotNil[T any](p map[string]any, key string, v *T) {
	if v != nil {
		p[key] = *v
	}
}

func putUUIDIfNotNil(p map[string]any, key string, v *uuid.UUID) {
	if v != nil {
		p[key] = v.String()
	}
}

// smsPayload — зеркало handler.smsToResponse, поле в поле, включая RFC3339 и omitempty.
func smsPayload(s *entity.Sms) map[string]any {
	p := map[string]any{
		"id":                         s.ID.String(),
		"message":                    s.Message,
		"correspondent_phone_number": s.CorrespondentPhoneNumber,
		"direction":                  string(s.Direction),
		"status":                     string(s.Status),
		"created_at":                 s.CreatedAt.Format(time.RFC3339),
		"updated_at":                 s.UpdatedAt.Format(time.RFC3339),
	}
	putIfNotNil(p, "error", s.Error)
	putIfNotNil(p, "device_took_name", s.DeviceTookName)
	putIfNotNil(p, "sim_took_slot", s.SimTookSlot)
	putUUIDIfNotNil(p, "requested_device_id", s.RequestedDeviceID)
	putUUIDIfNotNil(p, "requested_sim_id", s.RequestedSimID)
	putUUIDIfNotNil(p, "assigned_device_id", s.AssignedDeviceID)
	putUUIDIfNotNil(p, "device_took_id", s.DeviceTookID)
	putUUIDIfNotNil(p, "sim_took_id", s.SimTookID)
	return p
}

// SmsPayloadForTest / DevicePayloadForTest — экспорт smsPayload/devicePayload
// для контрактного теста в handler-пакете (webhook_payload_contract_test.go),
// который сверяет тело вебхука с REST-ответом. Единственная причина, по которой
// эти обёртки существуют, — тот тест: handler-пакет не может дотянуться до
// неэкспортированных функций этого файла напрямую.
func SmsPayloadForTest(sms *entity.Sms) map[string]any { return smsPayload(sms) }

func DevicePayloadForTest(device *entity.Device) map[string]any { return devicePayload(device) }

// devicePayload — зеркало handler.deviceToResponse, поле в поле. В отличие от
// smsPayload большинство необязательных полей deviceResponse едут БЕЗ omitempty
// (значит и null в JSON — часть контракта), поэтому кладутся в карту напрямую
// как указатели, а не через putIfNotNil.
func devicePayload(d *entity.Device) map[string]any {
	sims := make([]map[string]any, 0, len(d.SimList))
	for _, sim := range d.SimList {
		simMap := map[string]any{
			"id":       sim.ID,
			"slot":     sim.Slot,
			"operator": sim.Operator,
		}
		putIfNotNil(simMap, "carrier_id", sim.CarrierID)
		putIfNotNil(simMap, "phone_number", sim.PhoneNumber)
		sims = append(sims, simMap)
	}

	var defaultSimID *string
	if d.DefaultSimID != nil {
		s := d.DefaultSimID.String()
		defaultSimID = &s
	}
	var lastOnlineDate *int64
	if d.LastOnlineAt != nil {
		ts := d.LastOnlineAt.Unix()
		lastOnlineDate = &ts
	}

	return map[string]any{
		"device_id":          d.ID.String(),
		"short_id":           d.ShortID,
		"name":               d.Name,
		"is_online":          d.IsOnline,
		"is_active":          d.IsActive,
		"battery":            d.Battery,
		"is_charging":        d.IsCharging,
		"queue":              d.Queue,
		"backlog":            d.Backlog,
		"queue_capacity":     d.QueueCapacity,
		"balancer_weight":    d.BalancerWeight,
		"last_online_date":   lastOnlineDate,
		"default_sim_id":     defaultSimID,
		"sim_list":           sims,
		"agent_version":      d.AgentVersion,
		"android_version":    d.AndroidVersion,
		"android_id":         d.AndroidID,
		"online_instance_id": d.OnlineInstanceID,
	}
}
