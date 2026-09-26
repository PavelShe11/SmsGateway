package repo

import (
	"context"
	"database/sql"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/google/uuid"
)

func seedUser(t *testing.T, q *sqlcdb.Queries) uuid.UUID {
	t.Helper()
	u, err := q.CreateUser(context.Background(), uuid.NewString()+"@test.local")
	if err != nil {
		t.Fatalf("seed user: %v", err)
	}
	return u.ID
}

func seedWebhook(t *testing.T, q *sqlcdb.Queries, userID uuid.UUID, url string, events []string, isActive bool) uuid.UUID {
	t.Helper()
	w, err := q.CreateWebhook(context.Background(), sqlcdb.CreateWebhookParams{
		UserID: userID,
		Url:    url,
		Events: events,
	})
	if err != nil {
		t.Fatalf("seed webhook: %v", err)
	}
	if !isActive {
		if err := q.UpdateWebhookIsActive(context.Background(), sqlcdb.UpdateWebhookIsActiveParams{
			IsActive: false,
			ID:       w.ID,
			UserID:   userID,
		}); err != nil {
			t.Fatalf("pause webhook: %v", err)
		}
	}
	return w.ID
}

// deliveryWebhookIDs читает напрямую через tx, а не через sqlcdb.Queries: постановка в
// очередь — единственный запрос, который нужен этому пакету (EnqueueWebhookDeliveries),
// чтение обратно для проверки — забота теста, а не продакшен-кода.
func deliveryWebhookIDs(t *testing.T, tx *sql.Tx, userID uuid.UUID) []uuid.UUID {
	t.Helper()
	rows, err := tx.Query(
		`SELECT wd.webhook_id FROM webhook_deliveries wd
		 JOIN webhooks w ON w.id = wd.webhook_id
		 WHERE w.user_id = $1`,
		userID,
	)
	if err != nil {
		t.Fatalf("read deliveries: %v", err)
	}
	defer rows.Close()
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			t.Fatalf("scan delivery: %v", err)
		}
		ids = append(ids, id)
	}
	return ids
}

// Фильтр живёт в SQL (ANY(events) и is_active), поэтому проверяется на живой базе:
// в Go-коде этой логики нет и подменить её спаем нечего.
func TestEnqueueWebhookDeliveries_SkipsPausedAndUnsubscribed(t *testing.T) {
	q, tx := newTestTx(t)
	ctx := context.Background()

	userID := seedUser(t, q)
	active := seedWebhook(t, q, userID, "https://a.example.com/h", []string{"sms:created"}, true)
	paused := seedWebhook(t, q, userID, "https://b.example.com/h", []string{"sms:created"}, false)
	other := seedWebhook(t, q, userID, "https://c.example.com/h", []string{"device:register"}, true)

	if err := q.EnqueueWebhookDeliveries(ctx, sqlcdb.EnqueueWebhookDeliveriesParams{
		UserID: userID, Event: "sms:created", Payload: []byte(`{"id":"x"}`),
	}); err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	got := deliveryWebhookIDs(t, tx, userID)
	if len(got) != 1 || got[0] != active {
		t.Fatalf("only the active subscriber of sms:created must get a row; paused=%s other=%s got=%v",
			paused, other, got)
	}
}

// Вытеснение живёт целиком в SQL (DELETE внутри CTE), в Go-коде его нет —
// подменять спаем нечего, проверка только на живой базе.
func TestEnqueueSmsStatusDeliveries_SupersedesUndelivered(t *testing.T) {
	q, tx := newTestTx(t)
	ctx := context.Background()

	userID := seedUser(t, q)
	seedWebhook(t, q, userID, "https://s.example.com/h", []string{"sms:status", "sms:created"}, true)

	smsID := uuid.New()
	otherSmsID := uuid.New()
	statusPayload := func(id uuid.UUID, status string) []byte {
		return []byte(`{"id":"` + id.String() + `","status":"` + status + `"}`)
	}

	// Соседи, которых вытеснение трогать не должно.
	if err := q.EnqueueWebhookDeliveries(ctx, sqlcdb.EnqueueWebhookDeliveriesParams{
		UserID: userID, Event: "sms:created", Payload: statusPayload(smsID, "pending"),
	}); err != nil {
		t.Fatalf("enqueue sms:created: %v", err)
	}
	if err := q.EnqueueSmsStatusDeliveries(ctx, sqlcdb.EnqueueSmsStatusDeliveriesParams{
		UserID: userID, SmsID: otherSmsID.String(), Payload: statusPayload(otherSmsID, "sent"),
	}); err != nil {
		t.Fatalf("enqueue other sms:status: %v", err)
	}

	// Та, что застряла бы в ретраях, и следом свежая по тому же SMS.
	if err := q.EnqueueSmsStatusDeliveries(ctx, sqlcdb.EnqueueSmsStatusDeliveriesParams{
		UserID: userID, SmsID: smsID.String(), Payload: statusPayload(smsID, "sent"),
	}); err != nil {
		t.Fatalf("enqueue stale sms:status: %v", err)
	}
	if err := q.EnqueueSmsStatusDeliveries(ctx, sqlcdb.EnqueueSmsStatusDeliveriesParams{
		UserID: userID, SmsID: smsID.String(), Payload: statusPayload(smsID, "delivered"),
	}); err != nil {
		t.Fatalf("enqueue fresh sms:status: %v", err)
	}

	rows, err := tx.Query(
		`SELECT d.payload->>'status' FROM webhook_deliveries d
		 JOIN webhooks w ON w.id = d.webhook_id
		 WHERE w.user_id = $1 AND d.event = 'sms:status' AND d.payload->>'id' = $2
		   AND d.delivered_at IS NULL AND d.failed_at IS NULL`,
		userID, smsID.String())
	if err != nil {
		t.Fatalf("read queued statuses: %v", err)
	}
	defer rows.Close()
	var statuses []string
	for rows.Next() {
		var st string
		if err := rows.Scan(&st); err != nil {
			t.Fatalf("scan status: %v", err)
		}
		statuses = append(statuses, st)
	}
	if len(statuses) != 1 || statuses[0] != "delivered" {
		t.Fatalf("only the freshest sms:status must stay queued, got %v", statuses)
	}

	// sms:created по тому же SMS и sms:status по другому SMS обязаны уцелеть.
	if all := deliveryWebhookIDs(t, tx, userID); len(all) != 3 {
		t.Fatalf("superseding must not touch other events or other sms, got %d rows", len(all))
	}
}
