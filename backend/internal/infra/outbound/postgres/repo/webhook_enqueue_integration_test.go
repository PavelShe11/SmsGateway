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

	if err := rows.Err(); err != nil {
		t.Fatalf("iterate deliveries: %v", err)
	}

	return ids
}
