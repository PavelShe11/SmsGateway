package migrations_test

import (
	"database/sql"
	"os"
	"testing"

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

func TestQueueCapacity_CheckRejectsOutOfRange(t *testing.T) {
	db := openTestDB(t)

	for _, capacity := range []int{0, -1, 201} {
		tx, err := db.Begin()
		if err != nil {
			t.Fatalf("begin: %v", err)
		}
		_, err = tx.Exec(
			`INSERT INTO devices (name, short_id, queue_capacity) VALUES ('t', 'TEST01', $1)`,
			capacity,
		)
		if err == nil {
			t.Fatalf("queue_capacity=%d must be rejected by CHECK", capacity)
		}
		_ = tx.Rollback()
	}
}

func TestQueueCapacity_DefaultIs30(t *testing.T) {
	db := openTestDB(t)
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	var capacity int
	if err := tx.QueryRow(
		`INSERT INTO devices (name, short_id) VALUES ('t', 'TEST02') RETURNING queue_capacity`,
	).Scan(&capacity); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if capacity != 30 {
		t.Fatalf("default queue_capacity must be 30, got %d", capacity)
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
		`INSERT INTO devices (user_id, name, short_id)
		 VALUES ($1, 'test-device', substr(replace(gen_random_uuid()::text, '-', ''), 1, 8))
		 RETURNING id::text`, userID,
	).Scan(&id); err != nil {
		t.Fatalf("insert device: %v", err)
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

// Ноль запрещён по тому же доводу, что и нулевая ёмкость (§2): исключение устройства
// делает is_active, а два переключателя с одинаковым эффектом только путают.
func TestBalancerWeight_Range(t *testing.T) {
	db := openTestDB(t)

	for _, weight := range []int{0, -1, 101} {
		tx, err := db.Begin()
		if err != nil {
			t.Fatalf("begin: %v", err)
		}
		if _, err := tx.Exec(
			`INSERT INTO devices (name, short_id, balancer_weight) VALUES ('t', 'BW0001', $1)`, weight,
		); err == nil {
			t.Fatalf("balancer_weight=%d должен отвергаться CHECK", weight)
		}
		_ = tx.Rollback()
	}

	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	var weight int
	if err := tx.QueryRow(
		`INSERT INTO devices (name, short_id) VALUES ('t', 'BW0002') RETURNING balancer_weight`,
	).Scan(&weight); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if weight != 1 {
		t.Fatalf("дефолтный вес должен быть 1, got %d", weight)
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
