package repo

import (
	"database/sql"
	"testing"
	"time"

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
