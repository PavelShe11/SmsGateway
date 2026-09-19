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

// held_backlog обязан видеть SMS, чей якорь либо в подвесе, либо ушёл другому аккаунту —
// ровно то, что total_backlog (через JOIN на devices d WHERE d.user_id = $1) видеть не может.
func TestGetDeviceStatsSummary_HeldBacklogCountsAnchorInLimboOrGone(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	otherUserID := insertUser(t, tx)
	mine := insertDevice(t, tx, &userID)

	// В подвесе: SIM физически вынута.
	limboSim := insertSim(t, tx, mine, 0)
	if _, err := tx.Exec(`UPDATE sims SET device_id = NULL WHERE id = $1`, limboSim); err != nil {
		t.Fatalf("release sim: %v", err)
	}
	insertPendingSms(t, tx, userID, nil, nil, &limboSim)

	// Ушла другому аккаунту.
	foreignDevice := insertDevice(t, tx, &otherUserID)
	insertPendingSms(t, tx, userID, &foreignDevice, nil, nil)

	// Обычная адресованная SMS — не должна попасть в held_backlog, только в total_backlog.
	insertPendingSms(t, tx, userID, &mine, nil, nil)

	row, err := q.GetDeviceStatsSummary(context.Background(), userID)
	if err != nil {
		t.Fatalf("get stats summary: %v", err)
	}
	if row.HeldBacklog != 2 {
		t.Fatalf("held_backlog must count both the in-limbo sim and the device gone to another account, got %d", row.HeldBacklog)
	}
	if row.TotalBacklog != 1 {
		t.Fatalf("the ordinary addressed sms must still count toward total_backlog, got %d", row.TotalBacklog)
	}
}
