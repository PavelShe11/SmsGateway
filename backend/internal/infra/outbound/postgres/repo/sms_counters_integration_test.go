package repo

import (
	"context"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
)

// Счётчики учитывают поиск, но не статус: иначе при выбранном табе остальные обнулились бы.
func TestCountSmsByStatus_RespectsSearchIgnoresStatus(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)

	insert := func(phone, status string) {
		t.Helper()
		if _, err := tx.Exec(
			`INSERT INTO sms (user_id, message, correspondent_phone_number, direction, status)
			 VALUES ($1, 'm', $2, 'outgoing', $3)`, userID, phone, status); err != nil {
			t.Fatalf("insert sms: %v", err)
		}
	}
	insert("+71110000000", "delivered")
	insert("+71110000000", "delivered")
	insert("+71110000000", "pending")
	insert("+72220000000", "pending") // не попадает под поиск

	rows, err := q.CountSmsByStatus(context.Background(), sqlcdb.CountSmsByStatusParams{
		UserID: userID, Search: "+7111",
	})
	if err != nil {
		t.Fatalf("count by status: %v", err)
	}
	got := map[string]int64{}
	for _, r := range rows {
		got[r.Status] = r.Count
	}
	if got["delivered"] != 2 || got["pending"] != 1 || len(got) != 2 {
		t.Fatalf("counters must follow the search filter, got %v", got)
	}
}
