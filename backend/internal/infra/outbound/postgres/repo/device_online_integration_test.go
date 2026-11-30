package repo

import (
	"context"
	"database/sql"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// findDeviceRow читает строку устройства уже существующим FindDeviceByIDRaw —
// отдельного SELECT под тест заводить незачем.
func findDeviceRow(t *testing.T, q *sqlcdb.Queries, deviceID uuid.UUID) sqlcdb.FindDeviceByIDRawRow {
	t.Helper()
	row, err := q.FindDeviceByIDRaw(context.Background(), deviceID)
	if err != nil {
		t.Fatalf("find device: %v", err)
	}
	return row
}

// Переезд телефона между инстансами: A ещё думает, что владеет сокетом, B уже владеет.
// Снятие онлайна от A не должно гасить устройство, которое держит B.
func TestSetDeviceOffline_StaleConnDoesNotWin(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userID)
	connA, connB := uuid.New(), uuid.New()
	ctx := context.Background()

	if err := q.SetDeviceOnline(ctx, sqlcdb.SetDeviceOnlineParams{
		ID: deviceID, OnlineConnID: uuid.NullUUID{UUID: connA, Valid: true},
	}); err != nil {
		t.Fatalf("online A: %v", err)
	}
	if err := q.SetDeviceOnline(ctx, sqlcdb.SetDeviceOnlineParams{
		ID: deviceID, OnlineConnID: uuid.NullUUID{UUID: connB, Valid: true},
	}); err != nil {
		t.Fatalf("online B: %v", err)
	}

	n, err := q.SetDeviceOffline(ctx, sqlcdb.SetDeviceOfflineParams{
		ID: deviceID, OnlineConnID: uuid.NullUUID{UUID: connA, Valid: true},
	})
	if err != nil {
		t.Fatalf("offline A: %v", err)
	}
	if n != 0 {
		t.Fatalf("stale conn updated %d rows, want 0", n)
	}

	row := findDeviceRow(t, q, deviceID)
	if !row.IsOnline {
		t.Fatal("device must stay online — it is held by another instance")
	}
	if row.OnlineConnID.UUID != connB {
		t.Fatalf("owner changed to %v, want %v", row.OnlineConnID.UUID, connB)
	}
}

// Обычный путь: подключился и отключился на одном инстансе.
func TestSetDeviceOffline_OwnConnClearsOnline(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userID)
	connID := uuid.New()
	ctx := context.Background()

	if err := q.SetDeviceOnline(ctx, sqlcdb.SetDeviceOnlineParams{
		ID: deviceID, OnlineConnID: uuid.NullUUID{UUID: connID, Valid: true},
	}); err != nil {
		t.Fatalf("online: %v", err)
	}
	n, err := q.SetDeviceOffline(ctx, sqlcdb.SetDeviceOfflineParams{
		ID: deviceID, OnlineConnID: uuid.NullUUID{UUID: connID, Valid: true},
	})
	if err != nil {
		t.Fatalf("offline: %v", err)
	}
	if n != 1 {
		t.Fatalf("own conn updated %d rows, want 1", n)
	}

	row := findDeviceRow(t, q, deviceID)
	if row.IsOnline || row.OnlineConnID.Valid {
		t.Fatalf("device must be offline with cleared owner, got %+v", row)
	}
}

// Heartbeat приходит по уже зарегистрированному сокету и владельца не переписывает —
// иначе он затирал бы фенсинг раз в 30 секунд.
func TestUpdateDeviceHeartbeat_KeepsOnlineConnID(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userID)
	connID := uuid.New()
	ctx := context.Background()

	if err := q.SetDeviceOnline(ctx, sqlcdb.SetDeviceOnlineParams{
		ID: deviceID, OnlineConnID: uuid.NullUUID{UUID: connID, Valid: true},
	}); err != nil {
		t.Fatalf("online: %v", err)
	}
	online, err := q.UpdateDeviceHeartbeat(ctx, sqlcdb.UpdateDeviceHeartbeatParams{
		ID: deviceID, Battery: 50,
	})
	if err != nil {
		t.Fatalf("heartbeat: %v", err)
	}
	if !online {
		t.Fatal("heartbeat must report online for a connected device")
	}

	if row := findDeviceRow(t, q, deviceID); row.OnlineConnID.UUID != connID {
		t.Fatalf("heartbeat overwrote owner: %v", row.OnlineConnID)
	}
}

// Heartbeat не поднимает онлайн: строка без соединения остаётся offline, а запрос
// сообщает об этом вызывающему — по этому значению сервис рвёт сокет.
func TestUpdateDeviceHeartbeat_DoesNotSetOnline(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userID)

	online, err := q.UpdateDeviceHeartbeat(context.Background(), sqlcdb.UpdateDeviceHeartbeatParams{
		ID: deviceID, Battery: 50,
	})
	if err != nil {
		t.Fatalf("heartbeat: %v", err)
	}
	if online {
		t.Fatal("heartbeat must report offline for a device without a connection")
	}
	if row := findDeviceRow(t, q, deviceID); row.IsOnline {
		t.Fatal("heartbeat must not set is_online")
	}
}

// Переезд между инстансами обновляет владельца-инстанса тем же UPDATE, что и connID;
// дисконнект снимает оба поля вместе.
func TestSetDeviceOnline_TracksAndClearsInstanceID(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userID)
	ctx := context.Background()

	if err := q.SetDeviceOnline(ctx, sqlcdb.SetDeviceOnlineParams{
		ID:               deviceID,
		OnlineConnID:     uuid.NullUUID{UUID: uuid.New(), Valid: true},
		OnlineInstanceID: sql.NullString{String: "instance-a", Valid: true},
	}); err != nil {
		t.Fatalf("online A: %v", err)
	}
	connB := uuid.New()
	if err := q.SetDeviceOnline(ctx, sqlcdb.SetDeviceOnlineParams{
		ID:               deviceID,
		OnlineConnID:     uuid.NullUUID{UUID: connB, Valid: true},
		OnlineInstanceID: sql.NullString{String: "instance-b", Valid: true},
	}); err != nil {
		t.Fatalf("online B: %v", err)
	}

	row := findDeviceRow(t, q, deviceID)
	if row.OnlineInstanceID.String != "instance-b" {
		t.Fatalf("expected instance-b, got %+v", row.OnlineInstanceID)
	}

	if _, err := q.SetDeviceOffline(ctx, sqlcdb.SetDeviceOfflineParams{
		ID: deviceID, OnlineConnID: uuid.NullUUID{UUID: connB, Valid: true},
	}); err != nil {
		t.Fatalf("offline: %v", err)
	}

	row = findDeviceRow(t, q, deviceID)
	if row.OnlineInstanceID.Valid {
		t.Fatalf("expected online_instance_id cleared, got %+v", row.OnlineInstanceID)
	}
}

// FindByIDRaw должен донести online_instance_id из БД до entity.Device — иначе
// колонка остаётся видна только внутри репозитория.
func TestDeviceRepo_FindByIDRaw_MapsOnlineInstanceID(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userID)
	ctx := context.Background()

	if err := q.SetDeviceOnline(ctx, sqlcdb.SetDeviceOnlineParams{
		ID:               deviceID,
		OnlineConnID:     uuid.NullUUID{UUID: uuid.New(), Valid: true},
		OnlineInstanceID: sql.NullString{String: "instance-a", Valid: true},
	}); err != nil {
		t.Fatalf("online: %v", err)
	}

	repo := &DeviceRepo{q: q}
	device, err := repo.FindByIDRaw(ctx, deviceID)
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if device.OnlineInstanceID == nil || *device.OnlineInstanceID != "instance-a" {
		t.Fatalf("expected OnlineInstanceID=instance-a, got %v", device.OnlineInstanceID)
	}
}
