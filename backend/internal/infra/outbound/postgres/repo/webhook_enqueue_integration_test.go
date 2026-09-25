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
