package migrations_test

import (
	"encoding/json"
	"reflect"
	"testing"
)

func seedBindingSession(t *testing.T, userID string) string {
	t.Helper()
	db := openTestDB(t)
	var id string
	if err := db.QueryRow(
		`INSERT INTO device_binding_sessions (user_id, expires_at)
		 VALUES ($1, NOW() + INTERVAL '10 minutes') RETURNING id::text`, userID,
	).Scan(&id); err != nil {
		t.Fatalf("seed binding session: %v", err)
	}
	return id
}

// Событие уходит только на переход NULL -> устройство, вид несёт id сессии, data — deviceId.
func TestBindingSessionBound_NotifiesOnlyOnBind(t *testing.T) {
	db := openTestDB(t)
	l := listenUserEvents(t)
	userID, deviceID := seedOwnedDevice(t, db)
	l.drain() // Удаляем уведомление о создании устройства из подготовки теста.
	sessionID := seedBindingSession(t, userID)

	// Создание сессии ничего не шлёт.
	if got := kindsFor(l.drain(), userID); len(got) != 0 {
		t.Fatalf("session insert must be silent, got %v", got)
	}

	if _, err := db.Exec(`UPDATE device_binding_sessions SET bound_device_id = $2 WHERE id = $1`, sessionID, deviceID); err != nil {
		t.Fatalf("bind: %v", err)
	}
	events := l.drain()

	var bound []userEvent
	for _, ev := range events {
		if ev.UserID == userID {
			bound = append(bound, ev)
		}
	}
	if len(bound) != 1 || bound[0].Kind != "bound:"+sessionID {
		t.Fatalf("want one bound:%s event, got %+v", sessionID, bound)
	}
	var data map[string]string
	if err := json.Unmarshal([]byte(bound[0].Data), &data); err != nil {
		t.Fatalf("data must be JSON: %v", err)
	}
	if !reflect.DeepEqual(data, map[string]string{"deviceId": deviceID}) {
		t.Fatalf("data = %v, want deviceId=%s", data, deviceID)
	}

	// Любая последующая правка строки — тишина.
	if _, err := db.Exec(`UPDATE device_binding_sessions SET expires_at = expires_at + INTERVAL '1 minute' WHERE id = $1`, sessionID); err != nil {
		t.Fatalf("touch: %v", err)
	}
	if got := kindsFor(l.drain(), userID); len(got) != 0 {
		t.Fatalf("later update must be silent, got %v", got)
	}
}

// Удаление непривязанной сессии (истекла) не должно выглядеть как привязка.
func TestBindingSessionBound_DeleteOfUnboundIsSilent(t *testing.T) {
	db := openTestDB(t)
	l := listenUserEvents(t)
	userID, _ := seedOwnedDevice(t, db)
	sessionID := seedBindingSession(t, userID)
	l.drain()

	if _, err := db.Exec(`DELETE FROM device_binding_sessions WHERE id = $1`, sessionID); err != nil {
		t.Fatalf("delete: %v", err)
	}

	if got := kindsFor(l.drain(), userID); len(got) != 0 {
		t.Fatalf("deleting an unbound session must be silent, got %v", got)
	}
}

// Одноразовость переживает удаление устройства: строка уходит вместе с ним, а не
// возвращается в «непривязанные».
func TestBindingSession_DeletedWithBoundDevice(t *testing.T) {
	db := openTestDB(t)
	userID, deviceID := seedOwnedDevice(t, db)
	sessionID := seedBindingSession(t, userID)
	if _, err := db.Exec(`UPDATE device_binding_sessions SET bound_device_id = $2 WHERE id = $1`, sessionID, deviceID); err != nil {
		t.Fatalf("bind: %v", err)
	}

	if _, err := db.Exec(`DELETE FROM devices WHERE id = $1`, deviceID); err != nil {
		t.Fatalf("delete device: %v", err)
	}

	var n int
	if err := db.QueryRow(`SELECT count(*) FROM device_binding_sessions WHERE id = $1`, sessionID).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 0 {
		t.Fatalf("bound session must go with its device, %d rows left", n)
	}
}
