package repo

import (
	"context"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/google/uuid"
)

// Queue ("занято") ограничен ёмкостью по построению — гейт не назначит больше. Backlog
// показывает то, что Queue скрывает: SMS реально адресованы этому телефону, но гейта ещё не
// прошли. Сценарий — ровно тот, что видно в панели: ёмкость 5, отправлено 10 SMS одному
// телефону, "занято" застревает на 5/5, а вторая пятёрка не пропадает, а ждёт своей очереди.
func TestFindDeviceByID_BacklogBeyondCapacity(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userID)
	setCapacity(t, tx, deviceID, 5)

	// Первые 5 — гейт уже назначил (occupied).
	for i := 0; i < 5; i++ {
		assignSms(t, tx, userID, deviceID, "pending")
	}
	// Ещё 5 — адресованы этому телефону, но не назначены: гейт их не пропустил.
	for i := 0; i < 5; i++ {
		insertPendingSms(t, tx, userID, &deviceID, nil, nil)
	}

	row, err := q.FindDeviceByID(context.Background(), sqlcdb.FindDeviceByIDParams{
		ID: deviceID, UserID: uuid.NullUUID{UUID: userID, Valid: true},
	})
	if err != nil {
		t.Fatalf("find device: %v", err)
	}
	if row.Queue != 5 {
		t.Fatalf("queue must be capped at capacity, got %d", row.Queue)
	}
	if row.Backlog != 5 {
		t.Fatalf("backlog must count the 5 unassigned addressed sms, got %d", row.Backlog)
	}
}

// Ничьи SMS (без пожелания пользователя), которые балансировщик мог бы в будущем отдать
// этому телефону, не в бэклоге этого телефона — у них пока нет адресата.
func TestFindDeviceByID_BacklogIgnoresUnaddressedSms(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userID)

	insertPendingSms(t, tx, userID, nil, nil, nil)

	row, err := q.FindDeviceByID(context.Background(), sqlcdb.FindDeviceByIDParams{
		ID: deviceID, UserID: uuid.NullUUID{UUID: userID, Valid: true},
	})
	if err != nil {
		t.Fatalf("find device: %v", err)
	}
	if row.Backlog != 0 {
		t.Fatalf("unaddressed sms must not count toward this device's backlog, got %d", row.Backlog)
	}
}
