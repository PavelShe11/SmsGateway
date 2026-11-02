package repo

import (
	"context"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/google/uuid"
)

func TestListSmsSortsByStatusAt(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	older, newer := uuid.New(), uuid.New()
	unknown := uuid.New()
	// Creation/database update order is the reverse of status event order.
	_, err := tx.Exec(`INSERT INTO sms (id, user_id, message, correspondent_phone_number, direction, status, created_at, updated_at, status_at)
 VALUES ($1, $3, 'm', '+71110000000', 'outgoing', 'pending', '2026-01-02', '2026-01-04', '2026-01-03'),
        ($2, $3, 'm', '+71110000000', 'outgoing', 'pending', '2026-01-01', '2026-01-03', '2026-01-04')`, older, newer, userID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`INSERT INTO sms (id, user_id, message, correspondent_phone_number, direction, status, created_at, updated_at)
 VALUES ($1, $2, 'legacy', '+71110000000', 'outgoing', 'sent', '2026-01-05', '2026-01-06')`, unknown, userID); err != nil {
		t.Fatal(err)
	}

	for _, desc := range []bool{true, false} {
		want := []uuid.UUID{older, newer, unknown}
		if desc {
			want = []uuid.UUID{unknown, newer, older}
		}
		for page := 0; page < 3; page++ {
			rows, err := q.ListSms(context.Background(), sqlcdb.ListSmsParams{UserID: userID, SortDesc: desc, PageSize: 1, PageOffset: int32(page)})
			if err != nil {
				t.Fatal(err)
			}
			if len(rows) != 1 || rows[0].ID != want[page] {
				t.Fatalf("desc=%v page=%d: got %v, want %v", desc, page, rows, want[page])
			}
		}
	}
}
