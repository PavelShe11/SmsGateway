package migrations_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

type userEvent struct {
	Kind   string `json:"kind"`
	UserID string `json:"user_id"`
	Data   string `json:"data"`
}

type eventListener struct{ conn *pgx.Conn }

func listenUserEvents(t *testing.T) *eventListener {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set — integration test skipped")
	}
	conn, err := pgx.Connect(context.Background(), dsn)
	if err != nil {
		t.Fatalf("connect listener: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	if _, err := conn.Exec(context.Background(), "LISTEN user_event"); err != nil {
		t.Fatalf("listen: %v", err)
	}
	return &eventListener{conn: conn}
}

// drain читает уведомления, пока 300 мс не приходит новых: NOTIFY уходит на commit, который
// к этому моменту уже вернулся, так что тишина значит «больше не будет».
func (l *eventListener) drain() []userEvent {
	var got []userEvent
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		n, err := l.conn.WaitForNotification(ctx)
		cancel()
		if err != nil {
			return got
		}
		var ev userEvent
		if json.Unmarshal([]byte(n.Payload), &ev) == nil {
			got = append(got, ev)
		}
	}
}

func kindsFor(events []userEvent, userID string) []string {
	var kinds []string
	for _, ev := range events {
		if ev.UserID == userID {
			kinds = append(kinds, ev.Kind)
		}
	}
	return kinds
}

func seedUser(t *testing.T, db *sql.DB) string {
	t.Helper()
	var id string
	if err := db.QueryRow(
		`INSERT INTO users (email) VALUES (gen_random_uuid()::text || '@test') RETURNING id::text`,
	).Scan(&id); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM users WHERE id = $1`, id) })
	return id
}

// seedOwnedDevice коммитит пользователя с устройством и его настройками.
func seedOwnedDevice(t *testing.T, db *sql.DB) (userID, deviceID string) {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	userID = insertUserTx(t, tx)
	deviceID = insertDeviceTx(t, tx, userID)
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit seed: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM users WHERE id = $1`, userID) })
	return userID, deviceID
}

// Изменение данных панели даёт владельцу ровно одно событие нужного вида и без data.
func TestUserEventTriggers_PanelTablesNotifyOwner(t *testing.T) {
	db := openTestDB(t)
	l := listenUserEvents(t)

	cases := []struct{ name, stmt, kind string }{
		{"sms", `INSERT INTO sms (user_id, message, correspondent_phone_number, direction, status, requested_device_id)
			VALUES ('%[1]s', 'm', '+70000000000', 'outgoing', 'pending', '%[2]s')`, "sms"},
		{"devices", `UPDATE devices SET battery = 50 WHERE id = '%[2]s'`, "device"},
		{"device_settings", `UPDATE device_settings SET queue_capacity = 40 WHERE device_id = '%[2]s' AND user_id = '%[1]s'`, "device"},
		{"default_active", `UPDATE users SET device_default_is_active = false WHERE id = '%[1]s'`, "device"},
		{"default_capacity", `UPDATE users SET device_default_queue_capacity = 40 WHERE id = '%[1]s'`, "device"},
		{"default_weight", `UPDATE users SET device_default_balancer_weight = 2 WHERE id = '%[1]s'`, "device"},
		{"sims", `INSERT INTO sims (device_id, slot, operator) VALUES ('%[2]s', 0, 'x')`, "device"},
		{"api_keys", `INSERT INTO api_keys (user_id, name, key_hash)
			VALUES ('%[1]s', 'k', md5(random()::text) || md5(random()::text))`, "api_key"},
		{"webhooks", `INSERT INTO webhooks (user_id, url, events)
			VALUES ('%[1]s', 'https://x.example/h', ARRAY['sms:created'])`, "webhook"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			userID, deviceID := seedOwnedDevice(t, db)
			l.drain() // события самой подготовки данных

			if _, err := db.Exec(fmt.Sprintf(tc.stmt, userID, deviceID)); err != nil {
				t.Fatalf("exec: %v", err)
			}
			events := l.drain()

			if got := kindsFor(events, userID); !reflect.DeepEqual(got, []string{tc.kind}) {
				t.Fatalf("events for owner = %v, want [%s]", got, tc.kind)
			}
			for _, ev := range events {
				if ev.UserID == userID && ev.Data != "" {
					t.Fatalf("%s event must carry no data, got %q", tc.kind, ev.Data)
				}
			}
		})
	}
}

// Смена владельца: прежнему нужно убрать устройство из списка, новому — показать.
func TestUserEventTriggers_OwnerChangeNotifiesBothOwners(t *testing.T) {
	db := openTestDB(t)
	l := listenUserEvents(t)
	oldUser, deviceID := seedOwnedDevice(t, db)
	newUser := seedUser(t, db)
	l.drain()

	if _, err := db.Exec(`UPDATE devices SET user_id = $1 WHERE id = $2`, newUser, deviceID); err != nil {
		t.Fatalf("change owner: %v", err)
	}
	events := l.drain()

	for _, u := range []string{oldUser, newUser} {
		if got := kindsFor(events, u); !reflect.DeepEqual(got, []string{"device"}) {
			t.Fatalf("events for %s = %v, want [device]", u, got)
		}
	}
}

// Отвязанное устройство (user_id IS NULL) — уведомлять некого, и триггер не должен падать.
func TestUserEventTriggers_UnboundDeviceIsSilent(t *testing.T) {
	db := openTestDB(t)
	l := listenUserEvents(t)
	userID, deviceID := seedOwnedDevice(t, db)
	if _, err := db.Exec(`UPDATE devices SET user_id = NULL WHERE id = $1`, deviceID); err != nil {
		t.Fatalf("unbind: %v", err)
	}
	l.drain()

	if _, err := db.Exec(`UPDATE devices SET battery = 7 WHERE id = $1`, deviceID); err != nil {
		t.Fatalf("update orphan: %v", err)
	}

	if got := kindsFor(l.drain(), userID); len(got) != 0 {
		t.Fatalf("orphan device must notify nobody, got %v", got)
	}
}

// Откат транзакции не должен ничего слать: событие значит «в БД уже изменилось».
func TestUserEventTriggers_RollbackIsSilent(t *testing.T) {
	db := openTestDB(t)
	l := listenUserEvents(t)
	userID, deviceID := seedOwnedDevice(t, db)
	l.drain()

	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if _, err := tx.Exec(`UPDATE devices SET battery = 9 WHERE id = $1`, deviceID); err != nil {
		t.Fatalf("update: %v", err)
	}
	_ = tx.Rollback()

	if got := kindsFor(l.drain(), userID); len(got) != 0 {
		t.Fatalf("rolled back change must notify nobody, got %v", got)
	}
}

// Смена стратегии отвязки меняет сводку устройств (плитка Held) — владелец получает device.
// Запись той же стратегии ничего не шлёт.
func TestUserEventTriggers_UnbindStrategyChangeNotifiesDevice(t *testing.T) {
	db := openTestDB(t)
	l := listenUserEvents(t)
	userID := seedUser(t, db)
	l.drain() // события самой подготовки данных

	if _, err := db.Exec(`UPDATE users SET unbind_pending_sms_strategy = 'hold' WHERE id = $1`, userID); err != nil {
		t.Fatalf("set hold: %v", err)
	}
	if got := kindsFor(l.drain(), userID); !reflect.DeepEqual(got, []string{"device"}) {
		t.Fatalf("events after strategy change = %v, want [device]", got)
	}

	if _, err := db.Exec(`UPDATE users SET unbind_pending_sms_strategy = 'hold' WHERE id = $1`, userID); err != nil {
		t.Fatalf("set hold again: %v", err)
	}
	if got := kindsFor(l.drain(), userID); len(got) != 0 {
		t.Fatalf("events after same strategy = %v, want none", got)
	}
}
