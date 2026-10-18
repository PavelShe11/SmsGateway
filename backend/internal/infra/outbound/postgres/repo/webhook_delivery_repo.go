package repo

import (
	"context"
	"database/sql"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/webhook"
	"github.com/google/uuid"
)

// WebhookDeliveryRepo — обёртка воркера над очередью доставок: сырые строки
// sqlcdb приводятся к webhook.Delivery, а *int32 статуса — к sql.NullInt32
// туда и обратно, как везде в repo-слое.
type WebhookDeliveryRepo struct {
	q *sqlcdb.Queries
}

func NewWebhookDeliveryRepo(db sqlcdb.DBTX) *WebhookDeliveryRepo {
	return &WebhookDeliveryRepo{q: sqlcdb.New(db)}
}

func nullInt32FromPtr(v *int32) sql.NullInt32 {
	if v == nil {
		return sql.NullInt32{}
	}
	return sql.NullInt32{Int32: *v, Valid: true}
}

func (r *WebhookDeliveryRepo) Claim(ctx context.Context, limit int32) ([]webhook.Delivery, error) {
	rows, err := r.q.ClaimWebhookDeliveries(ctx, limit)
	if err != nil {
		return nil, postgres.WrapUnavailable(err)
	}
	deliveries := make([]webhook.Delivery, 0, len(rows))
	for _, row := range rows {
		deliveries = append(deliveries, webhook.Delivery{
			ID:         row.ID,
			WebhookID:  row.WebhookID,
			UserID:     row.UserID,
			URL:        row.Url,
			Event:      row.Event,
			Payload:    row.Payload,
			OccurredAt: row.OccurredAt,
			Attempts:   row.Attempts,
		})
	}
	return deliveries, nil
}

func (r *WebhookDeliveryRepo) MarkDone(ctx context.Context, id uuid.UUID, status *int32) error {
	return postgres.WrapUnavailable(r.q.MarkWebhookDeliveryDone(ctx, sqlcdb.MarkWebhookDeliveryDoneParams{
		ID:             id,
		LastStatusCode: nullInt32FromPtr(status),
	}))
}

func (r *WebhookDeliveryRepo) Reschedule(ctx context.Context, id uuid.UUID, status *int32, retryIn time.Duration, giveUp bool) error {
	return postgres.WrapUnavailable(r.q.RescheduleWebhookDelivery(ctx, sqlcdb.RescheduleWebhookDeliveryParams{
		ID:             id,
		LastStatusCode: nullInt32FromPtr(status),
		RetryIn:        retryIn,
		GiveUp:         giveUp,
	}))
}

func (r *WebhookDeliveryRepo) TouchWebhook(ctx context.Context, webhookID uuid.UUID, status *int32) error {
	return postgres.WrapUnavailable(r.q.TouchWebhookLastDelivery(ctx, sqlcdb.TouchWebhookLastDeliveryParams{
		ID:             webhookID,
		LastStatusCode: nullInt32FromPtr(status),
	}))
}
