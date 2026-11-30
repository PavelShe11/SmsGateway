package repo

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
)

var queueTracer = otel.Tracer("sms-gateway/webhook-queue")

type WebhookPacketRepo struct{ q *sqlcdb.Queries }

func NewWebhookPacketRepo(db sqlcdb.DBTX) *WebhookPacketRepo {
	return &WebhookPacketRepo{q: sqlcdb.New(db)}
}

func (r *WebhookPacketRepo) Claim(ctx context.Context, limit int32) ([]entity.WebhookDelivery, error) {
	if !postgres.InTx(ctx) {
		return nil, fmt.Errorf("webhook claim requires service transaction")
	}
	ctx, span := queueTracer.Start(ctx, "webhook.claim")
	defer span.End()
	ids, err := r.q.ClaimWebhookPacketIDs(ctx, limit)
	if err != nil {
		return nil, postgres.WrapUnavailable(err)
	}
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := r.q.LoadWebhookPacket(ctx, ids)
	if err != nil {
		return nil, postgres.WrapUnavailable(err)
	}
	out := make([]entity.WebhookDelivery, 0, len(rows))
	for _, d := range rows {
		if !d.Token.Valid {
			return nil, fmt.Errorf("claimed webhook delivery missing lease token")
		}
		out = append(out, entity.WebhookDelivery{ID: d.ID, WebhookID: d.WebhookID, UserID: d.UserID, URL: d.Url, EntityType: d.EntityType, EntityID: d.EntityID, Event: d.Event, Payload: d.Payload, CreateAt: d.CreateAt, Attempts: d.Attempts, Token: d.Token.UUID})
	}
	span.SetAttributes(attribute.Int("webhook.events", len(out)))
	return out, nil
}

func (r *WebhookPacketRepo) FinishGroup(ctx context.Context, results []entity.WebhookDeliveryResult) (bool, error) {
	if !postgres.InTx(ctx) {
		return false, fmt.Errorf("webhook result requires service transaction")
	}
	if len(results) == 0 {
		return false, nil
	}
	ctx, span := queueTracer.Start(ctx, "webhook.complete_group")
	defer span.End()
	first := results[0]
	ids := make([]uuid.UUID, 0, len(results))
	delays := make([]float64, 0, len(results))
	for _, result := range results {
		d := result.Delivery
		if d.WebhookID != first.Delivery.WebhookID || d.EntityType != first.Delivery.EntityType ||
			d.EntityID != first.Delivery.EntityID || d.Token != first.Delivery.Token || result.Success != first.Success {
			return false, fmt.Errorf("mixed webhook result group")
		}
		ids = append(ids, d.ID)
		delays = append(delays, result.RetryIn.Seconds())
	}
	status := sql.NullInt32{}
	if first.Status != nil {
		status = sql.NullInt32{Int32: *first.Status, Valid: true}
	}
	applied, err := r.q.FinishWebhookGroup(ctx, sqlcdb.FinishWebhookGroupParams{
		WebhookID: first.Delivery.WebhookID, Kind: first.Delivery.EntityType,
		EntityID: first.Delivery.EntityID, Token: first.Delivery.Token, Ids: ids,
		Success: first.Success, Status: status, Delays: delays,
	})
	if err != nil {
		return false, postgres.WrapUnavailable(err)
	}
	span.SetAttributes(attribute.Bool("webhook.result_applied", applied))
	if applied {
		err = r.q.TouchWebhookLastDelivery(ctx, sqlcdb.TouchWebhookLastDeliveryParams{
			ID: first.Delivery.WebhookID, LastStatusCode: status})
	}
	return applied, postgres.WrapUnavailable(err)
}
