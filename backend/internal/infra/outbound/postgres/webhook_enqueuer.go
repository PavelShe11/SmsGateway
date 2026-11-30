package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"sort"
	"time"
)

type WebhookEnqueuer struct{ q *sqlcdb.Queries }

func NewWebhookEnqueuer(db sqlcdb.DBTX) *WebhookEnqueuer {
	return &WebhookEnqueuer{
		q: sqlcdb.New(db),
	}
}

func (e *WebhookEnqueuer) enqueue(ctx context.Context, user uuid.UUID, kind string, id uuid.UUID, event string, payload any) error {
	ctx, span := otel.Tracer("sms-gateway/webhook-queue").Start(ctx, "webhook.enqueue")
	defer span.End()
	if !InTx(ctx) {
		return fmt.Errorf("webhook enqueue requires service transaction")
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return WrapUnavailable(
		e.q.EnqueueWebhookEvent(
			ctx,
			sqlcdb.EnqueueWebhookEventParams{
				Owner:    user,
				Kind:     kind,
				EntityID: id,
				Event:    event,
				Payload:  body,
			},
		),
	)
}

func (e *WebhookEnqueuer) EnqueueSms(ctx context.Context, user uuid.UUID, event string, s *entity.Sms) error {
	return e.enqueue(ctx, user, "sms", s.ID, event, smsPayload(s))
}

func (e *WebhookEnqueuer) EnqueueDevice(ctx context.Context, user uuid.UUID, event string, d *entity.Device) error {
	return e.enqueue(ctx, user, "device", d.ID, event, devicePayload(d))
}

func (e *WebhookEnqueuer) EnqueueDeviceInfoIfChanged(ctx context.Context, user uuid.UUID, before, after *entity.Device) error {
	old, err := json.Marshal(devicePayload(before))
	if err != nil {
		return err
	}
	fresh, err := json.Marshal(devicePayload(after))
	if err != nil {
		return err
	}
	if string(old) == string(fresh) {
		return nil
	}
	return e.enqueue(ctx, user, "device", after.ID, "device:info_updated", json.RawMessage(fresh))
}

func smsPayload(s *entity.Sms) map[string]any {
	p := map[string]any{"id": s.ID.String(), "direction": string(s.Direction), "status": string(s.Status),
		"created_at": s.CreatedAt.Format(time.RFC3339Nano), "updated_at": s.UpdatedAt.Format(time.RFC3339Nano)}
	p["status_at"] = s.StatusTime().Format(time.RFC3339Nano)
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

func devicePayload(d *entity.Device) map[string]any {
	sims := append([]entity.SimInfo(nil), d.SimList...)
	sort.Slice(sims, func(i, j int) bool {
		if sims[i].Slot != sims[j].Slot {
			return sims[i].Slot < sims[j].Slot
		}
		return sims[i].ID < sims[j].ID
	})
	values := make([]map[string]any, 0, len(sims))
	for _, sim := range sims {
		value := map[string]any{"id": sim.ID, "slot": sim.Slot, "operator": sim.Operator}
		putIfNotNil(value, "carrier_id", sim.CarrierID)
		putIfNotNil(value, "phone_number", sim.PhoneNumber)
		values = append(values, value)
	}
	return map[string]any{
		"device_id":       d.ID.String(),
		"status":          d.Status,
		"short_id":        d.ShortID,
		"name":            d.Name,
		"default_sim":     d.DefaultSimID,
		"sim_list":        values,
		"agent_version":   d.AgentVersion,
		"android_version": d.AndroidVersion,
	}
}

func putIfNotNil[T any](p map[string]any, key string, value *T) {
	if value != nil {
		p[key] = *value
	}
}

func putUUIDIfNotNil(p map[string]any, key string, value *uuid.UUID) {
	if value != nil {
		p[key] = value.String()
	}
}

func SmsPayloadForTest(s *entity.Sms) map[string]any {
	return smsPayload(s)
}

func DevicePayloadForTest(d *entity.Device) map[string]any {
	return devicePayload(d)
}
