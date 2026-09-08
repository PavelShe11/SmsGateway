package repo

import (
	"context"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/google/uuid"
)

// devices.user_id остаётся nullable, поэтому параметр владельца — uuid.NullUUID.
func sqlcdbFindDeviceByIDParams(deviceID, userID uuid.UUID) sqlcdb.FindDeviceByIDParams {
	return sqlcdb.FindDeviceByIDParams{
		ID:     deviceID,
		UserID: uuid.NullUUID{UUID: userID, Valid: true},
	}
}

// Одна строка devices, два аккаунта, разные настройки. Чтение по владельцу обязано
// отдавать настройки именно владельца — это и есть та изоляция, которой не было, когда
// настройки лежали колонками на devices.
func TestFindDeviceByID_ReturnsSettingsOfCurrentOwner(t *testing.T) {
	q, tx := newTestTx(t)
	ctx := context.Background()

	userA := insertUser(t, tx)
	userB := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userA)

	if _, err := tx.Exec(
		`UPDATE device_settings SET queue_capacity = 120, name = 'A phone', is_active = false
		 WHERE device_id = $1 AND user_id = $2`, deviceID, userA,
	); err != nil {
		t.Fatalf("tune A settings: %v", err)
	}
	if _, err := tx.Exec(
		`INSERT INTO device_settings (device_id, user_id, name, queue_capacity)
		 VALUES ($1, $2, 'B phone', 7)`, deviceID, userB,
	); err != nil {
		t.Fatalf("insert B settings: %v", err)
	}

	rowA, err := q.FindDeviceByID(ctx, sqlcdbFindDeviceByIDParams(deviceID, userA))
	if err != nil {
		t.Fatalf("find as A: %v", err)
	}
	if rowA.QueueCapacity != 120 || rowA.Name != "A phone" || rowA.IsActive {
		t.Fatalf("A must see its own settings, got capacity=%d name=%q active=%v",
			rowA.QueueCapacity, rowA.Name, rowA.IsActive)
	}

	// Владелец меняется — та же строка devices начинает читаться настройками B.
	if _, err := tx.Exec(`UPDATE devices SET user_id = $2 WHERE id = $1`, deviceID, userB); err != nil {
		t.Fatalf("switch owner: %v", err)
	}
	rowB, err := q.FindDeviceByID(ctx, sqlcdbFindDeviceByIDParams(deviceID, userB))
	if err != nil {
		t.Fatalf("find as B: %v", err)
	}
	if rowB.QueueCapacity != 7 || rowB.Name != "B phone" {
		t.Fatalf("B must see its own settings, got capacity=%d name=%q", rowB.QueueCapacity, rowB.Name)
	}
	if !rowB.IsActive {
		t.Fatalf("B must get its own default is_active=true, not A's false")
	}
}

// Полный цикл владения: A настроил → отвязался → владеет B → вернулся A.
// Настройки A обязаны пережить чужое владение и вернуться нетронутыми, а B — ни разу
// не увидеть значений A.
func TestProvisionSettings_RestoresPreviousOwnerSettings(t *testing.T) {
	q, tx := newTestTx(t)
	ctx := context.Background()
	r := &DeviceRepo{q: q}

	userA := insertUser(t, tx)
	userB := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userA)

	if _, err := tx.Exec(
		`UPDATE device_settings SET queue_capacity = 120, is_active = false
		 WHERE device_id = $1 AND user_id = $2`, deviceID, userA,
	); err != nil {
		t.Fatalf("tune A settings: %v", err)
	}

	// Отвязка с удержанием строки устройства.
	if _, err := tx.Exec(`UPDATE devices SET user_id = NULL WHERE id = $1`, deviceID); err != nil {
		t.Fatalf("unbind: %v", err)
	}

	// B привязывает то же железо — своя строка, свои дефолты.
	if _, err := tx.Exec(`UPDATE devices SET user_id = $2 WHERE id = $1`, deviceID, userB); err != nil {
		t.Fatalf("bind to B: %v", err)
	}
	if err := r.ProvisionSettings(ctx, deviceID, userB, "B phone"); err != nil {
		t.Fatalf("provision for B: %v", err)
	}
	var bCapacity int32
	var bActive bool
	if err := tx.QueryRow(
		`SELECT queue_capacity, is_active FROM device_settings WHERE device_id = $1 AND user_id = $2`,
		deviceID, userB,
	).Scan(&bCapacity, &bActive); err != nil {
		t.Fatalf("read B settings: %v", err)
	}
	if bCapacity != 30 || !bActive {
		t.Fatalf("B must get defaults, got capacity=%d active=%v", bCapacity, bActive)
	}

	// A возвращается — провижининг обязан НЕ перезаписать уцелевшую строку.
	if _, err := tx.Exec(`UPDATE devices SET user_id = $2 WHERE id = $1`, deviceID, userA); err != nil {
		t.Fatalf("rebind to A: %v", err)
	}
	if err := r.ProvisionSettings(ctx, deviceID, userA, "whatever"); err != nil {
		t.Fatalf("provision for A: %v", err)
	}
	var aCapacity int32
	var aActive bool
	if err := tx.QueryRow(
		`SELECT queue_capacity, is_active FROM device_settings WHERE device_id = $1 AND user_id = $2`,
		deviceID, userA,
	).Scan(&aCapacity, &aActive); err != nil {
		t.Fatalf("read A settings: %v", err)
	}
	if aCapacity != 120 || aActive {
		t.Fatalf("A settings must survive intact, got capacity=%d active=%v", aCapacity, aActive)
	}
}

// Слепок аккаунта, а не дефолты СУБД, если строка слепка есть.
func TestProvisionSettings_UsesAccountDefaults(t *testing.T) {
	q, tx := newTestTx(t)
	ctx := context.Background()
	r := &DeviceRepo{q: q}

	userID := insertUser(t, tx)
	if _, err := tx.Exec(
		`INSERT INTO user_device_defaults (user_id, is_active, queue_capacity, balancer_weight)
		 VALUES ($1, false, 100, 9)`, userID,
	); err != nil {
		t.Fatalf("insert defaults: %v", err)
	}

	var deviceID uuid.UUID
	if err := tx.QueryRow(
		`INSERT INTO devices (user_id, short_id) VALUES ($1, 'TEST03') RETURNING id`, userID,
	).Scan(&deviceID); err != nil {
		t.Fatalf("insert device: %v", err)
	}
	if err := r.ProvisionSettings(ctx, deviceID, userID, "New phone"); err != nil {
		t.Fatalf("provision: %v", err)
	}

	var capacity, weight int32
	var active bool
	var name string
	if err := tx.QueryRow(
		`SELECT name, is_active, queue_capacity, balancer_weight
		 FROM device_settings WHERE device_id = $1 AND user_id = $2`, deviceID, userID,
	).Scan(&name, &active, &capacity, &weight); err != nil {
		t.Fatalf("read settings: %v", err)
	}
	if active || capacity != 100 || weight != 9 {
		t.Fatalf("account snapshot must win over db defaults, got active=%v capacity=%d weight=%d", active, capacity, weight)
	}
	if name != "New phone" {
		t.Fatalf("name must come from the bind request, got %q", name)
	}
}
