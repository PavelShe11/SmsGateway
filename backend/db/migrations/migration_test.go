package migrations_test

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set — integration test skipped")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestDeviceSettings_CheckRejectsOutOfRange(t *testing.T) {
	db := openTestDB(t)

	cases := []struct {
		column string
		values []int
	}{
		{"queue_capacity", []int{0, -1, 201}},
		{"balancer_weight", []int{0, -1, 101}},
	}
	for _, c := range cases {
		for _, v := range c.values {
			tx, err := db.Begin()
			if err != nil {
				t.Fatalf("begin: %v", err)
			}
			var userID, deviceID string
			if err := tx.QueryRow(`INSERT INTO users (email) VALUES (gen_random_uuid()::text || '@t.local') RETURNING id`).Scan(&userID); err != nil {
				t.Fatalf("insert user: %v", err)
			}
			if err := tx.QueryRow(
				`INSERT INTO devices (user_id, short_id) VALUES ($1, 'TEST01') RETURNING id`, userID,
			).Scan(&deviceID); err != nil {
				t.Fatalf("insert device: %v", err)
			}
			_, err = tx.Exec(
				`INSERT INTO device_settings (device_id, user_id, name, `+c.column+`) VALUES ($1, $2, 't', $3)`,
				deviceID, userID, v,
			)
			if err == nil {
				t.Fatalf("%s=%d must be rejected by CHECK", c.column, v)
			}
			_ = tx.Rollback()
		}
	}
}

// Пара (устройство, пользователь) — первичный ключ: второй строки настроек на то же
// сочетание быть не может, иначе «какая из них настоящая» стало бы неразрешимым.
func TestDeviceSettings_PairIsUnique(t *testing.T) {
	db := openTestDB(t)
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	var userID, deviceID string
	if err := tx.QueryRow(`INSERT INTO users (email) VALUES (gen_random_uuid()::text || '@t.local') RETURNING id`).Scan(&userID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if err := tx.QueryRow(
		`INSERT INTO devices (user_id, short_id) VALUES ($1, 'TEST02') RETURNING id`, userID,
	).Scan(&deviceID); err != nil {
		t.Fatalf("insert device: %v", err)
	}
	if _, err := tx.Exec(
		`INSERT INTO device_settings (device_id, user_id, name) VALUES ($1, $2, 'first')`, deviceID, userID,
	); err != nil {
		t.Fatalf("first insert must succeed: %v", err)
	}
	if _, err := tx.Exec(
		`INSERT INTO device_settings (device_id, user_id, name) VALUES ($1, $2, 'second')`, deviceID, userID,
	); err == nil {
		t.Fatalf("duplicate (device_id, user_id) must be rejected by PK")
	}
}

// Дефолты живут теперь на device_settings, а не на devices: и ёмкость очереди, и вес
// балансировщика — настройки пары, поэтому проверяются одной вставкой.
func TestDeviceSettings_Defaults(t *testing.T) {
	db := openTestDB(t)
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	userID := insertUserTx(t, tx)
	deviceID := insertDeviceTx(t, tx, userID)

	var capacity, weight int
	if err := tx.QueryRow(
		`SELECT queue_capacity, balancer_weight FROM device_settings WHERE device_id = $1 AND user_id = $2`,
		deviceID, userID,
	).Scan(&capacity, &weight); err != nil {
		t.Fatalf("select settings: %v", err)
	}
	if capacity != 30 {
		t.Fatalf("default queue_capacity must be 30, got %d", capacity)
	}
	if weight != 1 {
		t.Fatalf("дефолтный вес должен быть 1, got %d", weight)
	}
}

func insertUserTx(t *testing.T, tx *sql.Tx) string {
	t.Helper()
	var id string
	if err := tx.QueryRow(
		`INSERT INTO users (email) VALUES (gen_random_uuid()::text || '@test') RETURNING id::text`,
	).Scan(&id); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	return id
}

func insertDeviceTx(t *testing.T, tx *sql.Tx, userID string) string {
	t.Helper()
	var id string
	if err := tx.QueryRow(
		`INSERT INTO devices (user_id, short_id)
		 VALUES ($1, substr(replace(gen_random_uuid()::text, '-', ''), 1, 8))
		 RETURNING id::text`, userID,
	).Scan(&id); err != nil {
		t.Fatalf("insert device: %v", err)
	}
	// Настройки обязательны для устройства с владельцем: owner-scoped запросы джойнят их
	// внутренним джойном, и устройство без строки настроек в выборку не попадёт.
	if _, err := tx.Exec(
		`INSERT INTO device_settings (device_id, user_id, name) VALUES ($1, $2, 'test-device')`,
		id, userID,
	); err != nil {
		t.Fatalf("insert device settings: %v", err)
	}
	return id
}

func TestSmsDispatchFields_ColumnsRenamed(t *testing.T) {
	db := openTestDB(t)

	for _, col := range []string{"requested_device_id", "requested_sim_id", "assigned_at", "handed_at"} {
		var exists bool
		if err := db.QueryRow(`SELECT EXISTS(
			SELECT 1 FROM information_schema.columns
			WHERE table_name = 'sms' AND column_name = $1)`, col).Scan(&exists); err != nil {
			t.Fatalf("query column %s: %v", col, err)
		}
		if !exists {
			t.Fatalf("column sms.%s must exist after migration", col)
		}
	}
	for _, col := range []string{"device_id", "sim_id"} {
		var exists bool
		if err := db.QueryRow(`SELECT EXISTS(
			SELECT 1 FROM information_schema.columns
			WHERE table_name = 'sms' AND column_name = $1)`, col).Scan(&exists); err != nil {
			t.Fatalf("query column %s: %v", col, err)
		}
		if exists {
			t.Fatalf("column sms.%s must be gone: переименование, а не добавление", col)
		}
	}
}

// Новая SMS рождается «пользователь хочет А, сервер ещё ничего не выдал, телефон не знает» —
// три независимых факта, и два из них пусты.
func TestSmsDispatchFields_NewRowStartsUnassigned(t *testing.T) {
	db := openTestDB(t)
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	userID := insertUserTx(t, tx)
	deviceID := insertDeviceTx(t, tx, userID)

	var assignedDevice, assignedAt, handedAt any
	if err := tx.QueryRow(`
		INSERT INTO sms (user_id, message, correspondent_phone_number, direction, status, requested_device_id)
		VALUES ($1, 'm', '+70000000000', 'outgoing', 'pending', $2)
		RETURNING assigned_device_id, assigned_at, handed_at`, userID, deviceID,
	).Scan(&assignedDevice, &assignedAt, &handedAt); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if assignedDevice != nil || assignedAt != nil || handedAt != nil {
		t.Fatalf("выдача и доставка должны быть пусты у новой SMS, got %v/%v/%v",
			assignedDevice, assignedAt, handedAt)
	}
}

func TestBalancerStrategy_DefaultIsLeastLoaded(t *testing.T) {
	db := openTestDB(t)
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	var strategy string
	if err := tx.QueryRow(
		`INSERT INTO users (email) VALUES ('bal-default@test') RETURNING balancer_strategy`,
	).Scan(&strategy); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if strategy != "least_loaded" {
		t.Fatalf("дефолт должен быть least_loaded, got %q", strategy)
	}
}

func TestBalancerStrategy_CheckRejectsUnknown(t *testing.T) {
	db := openTestDB(t)
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(
		`INSERT INTO users (email, balancer_strategy) VALUES ('bad@test', 'weighted_rr')`,
	); err == nil {
		t.Fatal("постороннее значение стратегии должно отвергаться CHECK")
	}
}

// Разные ON DELETE у двух таблиц — не случайность: накопленный вес удалённого устройства
// не значит ничего (CASCADE), а закладка должна пережить удаление, просто обнулившись,
// иначе круг начинался бы с ошибки FK (SET NULL).
func TestBalancerState_DeviceDeleteBehaviour(t *testing.T) {
	db := openTestDB(t)
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	userID := insertUserTx(t, tx)
	deviceID := insertDeviceTx(t, tx, userID)

	if _, err := tx.Exec(
		`INSERT INTO balancer_round_robin (user_id, last_device_id) VALUES ($1, $2)`, userID, deviceID,
	); err != nil {
		t.Fatalf("insert rotation: %v", err)
	}
	if _, err := tx.Exec(
		`INSERT INTO balancer_smooth_weight (device_id, current_weight) VALUES ($1, 5)`, deviceID,
	); err != nil {
		t.Fatalf("insert smooth: %v", err)
	}
	if _, err := tx.Exec(`DELETE FROM devices WHERE id = $1`, deviceID); err != nil {
		t.Fatalf("delete device: %v", err)
	}

	var lastDevice any
	if err := tx.QueryRow(
		`SELECT last_device_id FROM balancer_round_robin WHERE user_id = $1`, userID,
	).Scan(&lastDevice); err != nil {
		t.Fatalf("закладка должна остаться, обнулившись: %v", err)
	}
	if lastDevice != nil {
		t.Fatal("last_device_id должен стать NULL")
	}

	var smoothRows int
	if err := tx.QueryRow(
		`SELECT COUNT(*) FROM balancer_smooth_weight WHERE device_id = $1`, deviceID,
	).Scan(&smoothRows); err != nil {
		t.Fatalf("count smooth: %v", err)
	}
	if smoothRows != 0 {
		t.Fatal("накопленный вес удалённого устройства должен уйти вместе с ним")
	}
}

func TestWebhooks_RejectsDuplicateURLPerUser(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()

	var userID string
	if err := db.QueryRowContext(ctx,
		`INSERT INTO users (email) VALUES ($1) RETURNING id`,
		"wh-dup-"+uuid.NewString()+"@example.com").Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	t.Cleanup(func() { _, _ = db.ExecContext(ctx, `DELETE FROM users WHERE id = $1`, userID) })

	const url = "https://api.example.com/hooks/sms"
	if _, err := db.ExecContext(ctx,
		`INSERT INTO webhooks (user_id, url, events) VALUES ($1, $2, $3)`,
		userID, url, []string{"sms:created"}); err != nil {
		t.Fatalf("first insert: %v", err)
	}
	if _, err := db.ExecContext(ctx,
		`INSERT INTO webhooks (user_id, url, events) VALUES ($1, $2, $3)`,
		userID, url, []string{"sms:status"}); err == nil {
		t.Fatal("second insert with the same (user_id, url) must be rejected by the unique index")
	}
}
