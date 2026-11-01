package repo

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/google/uuid"
)

func TestWebhookEventEditing_PreservesPendingAndRetryDeliveries(t *testing.T) {
	for _, retry := range []bool{false, true} {
		name := "pending"
		if retry {
			name = "retry"
		}
		t.Run(name, func(t *testing.T) {
			q, tx := newTestTx(t)
			ctx := context.Background()
			userID := seedUser(t, q)
			webhookID := seedWebhook(t, q, userID, "https://editing.example.com/h", []string{"sms:received"}, true)
			enqueue := func(id string) {
				t.Helper()
				if err := q.EnqueueWebhookDeliveries(ctx, sqlcdb.EnqueueWebhookDeliveriesParams{
					UserID: userID, Event: "sms:received", Payload: []byte(`{"id":"` + id + `"}`),
				}); err != nil {
					t.Fatalf("enqueue: %v", err)
				}
			}
			enqueue("before")
			var deliveryID uuid.UUID
			if err := tx.QueryRow(`SELECT id FROM webhook_deliveries WHERE webhook_id = $1`, webhookID).Scan(&deliveryID); err != nil {
				t.Fatalf("read queued delivery: %v", err)
			}
			if retry {
				// Model an unsuccessful attempt with its retry now due.
				if _, err := tx.Exec(`UPDATE webhook_deliveries SET attempts = 1 WHERE id = $1`, deliveryID); err != nil {
					t.Fatalf("record attempt: %v", err)
				}
				if err := q.RescheduleWebhookDelivery(ctx, sqlcdb.RescheduleWebhookDeliveryParams{ID: deliveryID}); err != nil {
					t.Fatalf("reschedule: %v", err)
				}
			}
			if _, err := tx.Exec(`UPDATE webhooks SET events = ARRAY['sms:created']::text[] WHERE id = $1`, webhookID); err != nil {
				t.Fatalf("edit events: %v", err)
			}
			enqueue("after")
			if ids := deliveryWebhookIDs(t, tx, userID); len(ids) != 1 {
				t.Fatalf("editing must preserve the old delivery and exclude new ones, got %d", len(ids))
			}
			claimed, err := q.ClaimWebhookDeliveries(ctx, 10000)
			if err != nil {
				t.Fatalf("claim: %v", err)
			}
			for _, d := range claimed {
				if d.ID == deliveryID {
					wantAttempts := int32(1)
					if retry {
						wantAttempts++
					}
					var payload struct {
						ID string `json:"id"`
					}
					if err := json.Unmarshal(d.Payload, &payload); err != nil {
						t.Fatalf("decode preserved payload: %v", err)
					}
					if d.Attempts != wantAttempts || payload.ID != "before" || d.Event != "sms:received" {
						t.Fatalf("unexpected preserved delivery: %+v", d)
					}
					return
				}
			}
			t.Fatal("delivery queued before editing must remain claimable")
		})
	}
}

func TestWebhookEventEditing_StatusSupersedingStillRemovesExcludedEvent(t *testing.T) {
	q, tx := newTestTx(t)
	ctx := context.Background()
	userID := seedUser(t, q)
	webhookID := seedWebhook(t, q, userID, "https://editing-status.example.com/h", []string{"sms:status"}, true)
	smsID := uuid.NewString()
	status := func(value string) {
		t.Helper()
		if err := q.EnqueueSmsStatusDeliveries(ctx, sqlcdb.EnqueueSmsStatusDeliveriesParams{
			UserID: userID, SmsID: smsID, Payload: []byte(`{"id":"` + smsID + `","status":"` + value + `"}`),
		}); err != nil {
			t.Fatalf("enqueue status: %v", err)
		}
	}
	status("sent")
	if _, err := tx.Exec(`UPDATE webhooks SET events = ARRAY['sms:received']::text[] WHERE id = $1`, webhookID); err != nil {
		t.Fatalf("edit events: %v", err)
	}
	if ids := deliveryWebhookIDs(t, tx, userID); len(ids) != 1 {
		t.Fatalf("editing alone must preserve queued status, got %d rows", len(ids))
	}
	status("delivered")
	if ids := deliveryWebhookIDs(t, tx, userID); len(ids) != 0 {
		t.Fatalf("next status must remove stale status without enqueuing an excluded event, got %d rows", len(ids))
	}
}
