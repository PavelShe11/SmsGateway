package repo

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/google/uuid"
)

// assignSmsAt — assignSms с явным created_at. now() внутри одной транзакции Postgres
// возвращает одно и то же значение для всех операторов (§ время транзакции), поэтому две
// вставки через assignSms подряд получили бы неразличимый created_at — тот же случай, что
// insertPendingSmsAt уже решает для непривязанных SMS (sms_claim_integration_test.go).
func assignSmsAt(t *testing.T, tx *sql.Tx, userID, deviceID uuid.UUID, status string, at time.Time) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := tx.QueryRow(
		`INSERT INTO sms (user_id, message, correspondent_phone_number, direction, status, assigned_device_id, created_at, updated_at)
		 VALUES ($1, 'm', '+70000000000', 'outgoing', $2, $3, $4, $4) RETURNING id`,
		userID, status, deviceID, at,
	).Scan(&id); err != nil {
		t.Fatalf("insert assigned sms at: %v", err)
	}
	return id
}

// Предикат подбора и условие фиксации обязаны совпадать (§8), а обе выборки —
// делить телефонную очередь ровно по handed_at, без пересечения и без дыр.
func TestFindSmsForDevice_SplitsByHandedAt(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userID)
	otherID := insertDevice(t, tx, &userID)

	unhanded := assignSms(t, tx, userID, deviceID, "pending")
	handed := assignSms(t, tx, userID, deviceID, "pending")
	setHanded(t, tx, handed)
	assignSms(t, tx, userID, otherID, "pending") // чужой телефон
	sent := assignSms(t, tx, userID, deviceID, "sent")
	_ = sent

	claimed, err := q.FindSmsForDevice(context.Background(), sqlcdb.FindSmsForDeviceParams{
		AssignedDeviceID: uuid.NullUUID{UUID: deviceID, Valid: true}, Handed: false,
	})
	if err != nil {
		t.Fatalf("find unhanded: %v", err)
	}
	if len(claimed) != 1 || claimed[0].ID != unhanded {
		t.Fatalf("got %d rows, want only the unhanded one", len(claimed))
	}

	resend, err := q.FindSmsForDevice(context.Background(), sqlcdb.FindSmsForDeviceParams{
		AssignedDeviceID: uuid.NullUUID{UUID: deviceID, Valid: true}, Handed: true,
	})
	if err != nil {
		t.Fatalf("find handed: %v", err)
	}
	if len(resend) != 1 || resend[0].ID != handed {
		t.Fatalf("got %d rows, want only the handed one", len(resend))
	}
}

// FIFO по всему телефону — тот же порядок, что у прохода (§7).
func TestFindSmsForDevice_FifoOrder(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userID)

	base := time.Now()
	first := assignSmsAt(t, tx, userID, deviceID, "pending", base)
	second := assignSmsAt(t, tx, userID, deviceID, "pending", base.Add(time.Second))

	rows, err := q.FindSmsForDevice(context.Background(), sqlcdb.FindSmsForDeviceParams{
		AssignedDeviceID: uuid.NullUUID{UUID: deviceID, Valid: true}, Handed: false,
	})
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if len(rows) != 2 || rows[0].ID != first || rows[1].ID != second {
		t.Fatal("rows must come back in created_at, id order")
	}
}
