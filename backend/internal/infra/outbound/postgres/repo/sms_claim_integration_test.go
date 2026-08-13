package repo

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func newTestTx(t *testing.T) (*sqlcdb.Queries, *sql.Tx) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set — integration test skipped")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	t.Cleanup(func() {
		_ = tx.Rollback()
		_ = db.Close()
	})
	return sqlcdb.New(tx), tx
}

func insertUser(t *testing.T, tx *sql.Tx) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := tx.QueryRow(
		`INSERT INTO users (email) VALUES ($1) RETURNING id`,
		uuid.NewString()+"@test.local",
	).Scan(&id); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	return id
}

// short_id — NOT NULL без дефолта (миграция 000008), token_hash у devices больше нет
// (уехал в device_sessions, миграция 000015), поэтому вставляем только то, что реально есть.
func insertDevice(t *testing.T, tx *sql.Tx, userID *uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := tx.QueryRow(
		`INSERT INTO devices (user_id, name, short_id)
		 VALUES ($1, 'test-device', UPPER(SUBSTR(REPLACE(gen_random_uuid()::text, '-', ''), 1, 8)))
		 RETURNING id`,
		userID,
	).Scan(&id); err != nil {
		t.Fatalf("insert device: %v", err)
	}
	return id
}

func insertSim(t *testing.T, tx *sql.Tx, deviceID uuid.UUID, slot int) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := tx.QueryRow(
		`INSERT INTO sims (device_id, slot) VALUES ($1, $2) RETURNING id`,
		deviceID, slot,
	).Scan(&id); err != nil {
		t.Fatalf("insert sim: %v", err)
	}
	return id
}

func insertPendingSms(t *testing.T, tx *sql.Tx, userID uuid.UUID, deviceID, simID *uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := tx.QueryRow(
		`INSERT INTO sms (user_id, message, correspondent_phone_number, direction, status, device_id, sim_id)
		 VALUES ($1, 'test', '+70000000000', 'outgoing', 'pending', $2, $3) RETURNING id`,
		userID, deviceID, simID,
	).Scan(&id); err != nil {
		t.Fatalf("insert sms: %v", err)
	}
	return id
}

func readSms(t *testing.T, tx *sql.Tx, smsID uuid.UUID) (status string, deviceID, deviceTookID uuid.NullUUID) {
	t.Helper()
	if err := tx.QueryRow(
		`SELECT status, device_id, device_took_id FROM sms WHERE id = $1`, smsID,
	).Scan(&status, &deviceID, &deviceTookID); err != nil {
		t.Fatalf("read sms: %v", err)
	}
	return
}

func claim(t *testing.T, q *sqlcdb.Queries, deviceID, smsID uuid.UUID) int64 {
	t.Helper()
	n, err := q.ClaimSmsForDevice(context.Background(), sqlcdb.ClaimSmsForDeviceParams{
		DeviceID: uuid.NullUUID{UUID: deviceID, Valid: true},
		ID:       smsID,
	})
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	return n
}

// 1. Гонка за ничью SMS: замок работает, второй участник уходит ни с чем.
func TestClaim_UnassignedSms_OnlyFirstDeviceWins(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	d1 := insertDevice(t, tx, &userID)
	d2 := insertDevice(t, tx, &userID)
	smsID := insertPendingSms(t, tx, userID, nil, nil)

	if n := claim(t, q, d1, smsID); n != 1 {
		t.Fatalf("first claim must win, got %d affected rows", n)
	}
	if n := claim(t, q, d2, smsID); n != 0 {
		t.Fatalf("second claim must lose, got %d affected rows", n)
	}

	_, deviceID, _ := readSms(t, tx, smsID)
	if !deviceID.Valid || deviceID.UUID != d1 {
		t.Fatalf("device_id must stay with the winner %s, got %v", d1, deviceID)
	}
}

// 2. Регрессия на сам баг: клейм не трогает ни статус, ни device_took_id.
func TestClaim_KeepsPendingAndLeavesDeviceTookEmpty(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userID)
	smsID := insertPendingSms(t, tx, userID, nil, nil)

	claim(t, q, deviceID, smsID)

	status, _, deviceTookID := readSms(t, tx, smsID)
	if status != "pending" {
		t.Fatalf("status must stay pending until the device confirms, got %q", status)
	}
	if deviceTookID.Valid {
		t.Fatalf("device_took_id must stay empty until the device confirms, got %v", deviceTookID.UUID)
	}
}

// 3. Повторная выдача той же задачи тому же устройству — это retry, а не проигрыш гонки.
func TestClaim_SameDeviceAgain_Succeeds(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userID)
	smsID := insertPendingSms(t, tx, userID, nil, nil)

	claim(t, q, deviceID, smsID)
	if n := claim(t, q, deviceID, smsID); n != 1 {
		t.Fatalf("re-claim by the same device must succeed, got %d affected rows", n)
	}
}

// 4. "hold"-fallback: адресат больше не устройство владельца SMS — назначение перезаписывается.
func TestClaim_HoldFallback_ReassignsFromForeignDevice(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	foreign := insertDevice(t, tx, nil) // уже отвязано: user_id IS NULL
	mine := insertDevice(t, tx, &userID)
	smsID := insertPendingSms(t, tx, userID, &foreign, nil)

	if n := claim(t, q, mine, smsID); n != 1 {
		t.Fatalf("claim must reassign sms addressed to a device that is no longer ours, got %d", n)
	}

	_, deviceID, _ := readSms(t, tx, smsID)
	if !deviceID.Valid || deviceID.UUID != mine {
		t.Fatalf("device_id must be rewritten to %s, got %v", mine, deviceID)
	}
}

// 5. SMS адресована SIM чужого устройства — клейм не проходит.
func TestClaim_SimOfAnotherDevice_Rejected(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	withSim := insertDevice(t, tx, &userID)
	other := insertDevice(t, tx, &userID)
	simID := insertSim(t, tx, withSim, 0)
	smsID := insertPendingSms(t, tx, userID, nil, &simID)

	if n := claim(t, q, other, smsID); n != 0 {
		t.Fatalf("device without the addressed sim must not claim, got %d affected rows", n)
	}
}

// 6. Первый отчёт фиксирует SMS только за назначенным устройством.
func TestUpdateSmsDeviceTook_FirstReportRequiresAssignment(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	assigned := insertDevice(t, tx, &userID)
	stranger := insertDevice(t, tx, &userID)
	smsID := insertPendingSms(t, tx, userID, &assigned, nil)

	report := func(deviceID uuid.UUID) {
		t.Helper()
		if err := q.UpdateSmsDeviceTook(context.Background(), sqlcdb.UpdateSmsDeviceTookParams{
			DeviceTookID: uuid.NullUUID{UUID: deviceID, Valid: true},
			Status:       "processing",
			ID:           smsID,
		}); err != nil {
			t.Fatalf("update device took: %v", err)
		}
	}

	report(stranger)
	if status, _, took := readSms(t, tx, smsID); took.Valid || status != "pending" {
		t.Fatalf("unassigned device must not take the sms: status=%q took=%v", status, took)
	}

	report(assigned)
	status, _, took := readSms(t, tx, smsID)
	if status != "processing" || !took.Valid || took.UUID != assigned {
		t.Fatalf("assigned device must take the sms: status=%q took=%v", status, took)
	}
}
