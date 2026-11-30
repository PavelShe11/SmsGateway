package repo

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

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
		`INSERT INTO devices (user_id, short_id)
		 VALUES ($1, UPPER(SUBSTR(REPLACE(gen_random_uuid()::text, '-', ''), 1, 8)))
		 RETURNING id`,
		userID,
	).Scan(&id); err != nil {
		t.Fatalf("insert device: %v", err)
	}
	// Настройки теперь обязательны для устройства с владельцем: owner-scoped запросы
	// джойнят их внутренним джойном, и устройство без строки настроек в выборку не попадёт.
	if userID != nil {
		if _, err := tx.Exec(
			`INSERT INTO device_settings (device_id, user_id, name) VALUES ($1, $2, 'test-device')`,
			id, *userID,
		); err != nil {
			t.Fatalf("insert device settings: %v", err)
		}
	}
	return id
}

func setCapacity(t *testing.T, tx *sql.Tx, deviceID uuid.UUID, capacity int) {
	t.Helper()
	if _, err := tx.Exec(`UPDATE device_settings SET queue_capacity = $2 WHERE device_id = $1`, deviceID, capacity); err != nil {
		t.Fatalf("set capacity: %v", err)
	}
}

func setOnline(t *testing.T, tx *sql.Tx, deviceID uuid.UUID, online bool) {
	t.Helper()
	// CHECK devices_online_consistent: is_online и online_conn_id меняются только вместе.
	if _, err := tx.Exec(
		`INSERT INTO instances(id,last_seen_at) VALUES('test-fixture',NOW()) ON CONFLICT(id) DO UPDATE SET last_seen_at=NOW();`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`UPDATE devices SET is_online = $2, online_conn_id = CASE WHEN $2 THEN gen_random_uuid() END, online_instance_id = CASE WHEN $2 THEN 'test-fixture' END WHERE id = $1`,
		deviceID, online,
	); err != nil {
		t.Fatalf("set online: %v", err)
	}
	if online {
		if _, err := tx.Exec(`UPDATE devices SET status='ready' WHERE id=$1`, deviceID); err != nil {
			t.Fatal(err)
		}
	}
}

func setActive(t *testing.T, tx *sql.Tx, deviceID uuid.UUID, active bool) {
	t.Helper()
	if _, err := tx.Exec(`UPDATE device_settings SET is_active = $2 WHERE device_id = $1`, deviceID, active); err != nil {
		t.Fatalf("set active: %v", err)
	}
}

func setHoldDegrade(t *testing.T, tx *sql.Tx, userID uuid.UUID, enabled bool) {
	t.Helper()
	if _, err := tx.Exec(`UPDATE users SET hold_degrade_to_reassign = $2 WHERE id = $1`, userID, enabled); err != nil {
		t.Fatalf("set hold degrade: %v", err)
	}
}

// setHanded — телефон, возможно, уже получил задачу в сокет: бронь больше не
// пересматриваема (§6, §8).
func setHanded(t *testing.T, tx *sql.Tx, smsID uuid.UUID) {
	t.Helper()
	if _, err := tx.Exec(`UPDATE sms SET handed_at = NOW() WHERE id = $1`, smsID); err != nil {
		t.Fatalf("set handed: %v", err)
	}
}

// insertPendingSmsAt — для проверки FIFO нужен явный created_at, а не NOW() по умолчанию:
// вставки в цикле в пределах одной транзакции могут получить неразличимый момент времени.
func insertPendingSmsAt(t *testing.T, tx *sql.Tx, userID uuid.UUID, at time.Time) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := tx.QueryRow(
		`INSERT INTO sms (user_id, message, correspondent_phone_number, direction, status, created_at, updated_at)
		 VALUES ($1, 'test', '+70000000000', 'outgoing', 'pending', $2, $2) RETURNING id`,
		userID, at,
	).Scan(&id); err != nil {
		t.Fatalf("insert pending sms at: %v", err)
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

// deviceID — пожелание пользователя ("кому адресована"), assignedDeviceID — выдача сервера
// ("кто её сейчас держит"): после разделения полей это два независимых входа.
func insertPendingSms(t *testing.T, tx *sql.Tx, userID uuid.UUID, deviceID, assignedDeviceID, simID *uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := tx.QueryRow(
		`INSERT INTO sms (user_id, message, correspondent_phone_number, direction, status, requested_device_id, assigned_device_id, requested_sim_id)
		 VALUES ($1, 'test', '+70000000000', 'outgoing', 'pending', $2, $3, $4) RETURNING id`,
		userID, deviceID, assignedDeviceID, simID,
	).Scan(&id); err != nil {
		t.Fatalf("insert sms: %v", err)
	}
	return id
}

// assignSms кладёт SMS, уже занимающую место на устройстве.
func assignSms(t *testing.T, tx *sql.Tx, userID, deviceID uuid.UUID, status string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := tx.QueryRow(
		`INSERT INTO sms (user_id, message, correspondent_phone_number, direction, status, assigned_device_id)
		 VALUES ($1, 'm', '+70000000000', 'outgoing', $2, $3) RETURNING id`,
		userID, status, deviceID,
	).Scan(&id); err != nil {
		t.Fatalf("insert assigned sms: %v", err)
	}
	return id
}

// Результат клейма живёт в assigned_device_id — device_id остаётся пожеланием пользователя.
func readSms(t *testing.T, tx *sql.Tx, smsID uuid.UUID) (status string, assignedDeviceID, deviceTookID uuid.NullUUID) {
	t.Helper()
	if err := tx.QueryRow(
		`SELECT status, assigned_device_id, device_took_id FROM sms WHERE id = $1`, smsID,
	).Scan(&status, &assignedDeviceID, &deviceTookID); err != nil {
		t.Fatalf("read sms: %v", err)
	}
	return
}

func claim(t *testing.T, q *sqlcdb.Queries, deviceID, smsID uuid.UUID) int64 {
	t.Helper()
	n, err := q.ClaimSmsForDevice(context.Background(), claimParams(t, q, deviceID, smsID))
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	return n
}

// 1. Гонка за ничью SMS: замок работает, второй участник уходит ни с чем — ПОСЛЕ того,
// как первая выдача помечена handed_at. До этого момента бронь намеренно пересматриваема
// любым кандидатом (§6, §8) — см. TestClaim_UnhandedAssignedToAnotherDevice_CanBeReassigned;
// защита от повторного клейма начинается ровно с handed_at, а не с самого факта выдачи.
func TestClaim_UnassignedSms_OnlyFirstDeviceWins(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	d1 := insertDevice(t, tx, &userID)
	d2 := insertDevice(t, tx, &userID)
	smsID := insertPendingSms(t, tx, userID, nil, nil, nil)

	if n := claim(t, q, d1, smsID); n != 1 {
		t.Fatalf("first claim must win, got %d affected rows", n)
	}
	setHanded(t, tx, smsID) // задача ушла в сокет — бронь больше не пересматриваема
	if n := claim(t, q, d2, smsID); n != 0 {
		t.Fatalf("second claim must lose, got %d affected rows", n)
	}

	_, assigned, _ := readSms(t, tx, smsID)
	if !assigned.Valid || assigned.UUID != d1 {
		t.Fatalf("assigned_device_id must stay with the winner %s, got %v", d1, assigned)
	}
}

// 2. Регрессия на сам баг: клейм не трогает ни статус, ни device_took_id.
func TestClaim_KeepsPendingAndLeavesDeviceTookEmpty(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userID)
	smsID := insertPendingSms(t, tx, userID, nil, nil, nil)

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
	smsID := insertPendingSms(t, tx, userID, nil, nil, nil)

	claim(t, q, deviceID, smsID)
	if n := claim(t, q, deviceID, smsID); n != 1 {
		t.Fatalf("re-claim by the same device must succeed, got %d affected rows", n)
	}
}

// 4. "hold"-fallback: держатель больше не устройство владельца SMS — выдача перезаписывается.
func TestClaim_HoldFallback_ReassignsFromForeignDevice(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	foreign := insertDevice(t, tx, nil) // уже отвязано: user_id IS NULL
	mine := insertDevice(t, tx, &userID)
	smsID := insertPendingSms(t, tx, userID, nil, &foreign, nil)

	if n := claim(t, q, mine, smsID); n != 1 {
		t.Fatalf("claim must reassign sms held by a device that is no longer ours, got %d", n)
	}

	_, assigned, _ := readSms(t, tx, smsID)
	if !assigned.Valid || assigned.UUID != mine {
		t.Fatalf("assigned_device_id must be rewritten to %s, got %v", mine, assigned)
	}
}

// 5. SMS адресована SIM чужого устройства — клейм не проходит.
func TestClaim_SimOfAnotherDevice_Rejected(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	withSim := insertDevice(t, tx, &userID)
	other := insertDevice(t, tx, &userID)
	simID := insertSim(t, tx, withSim, 0)
	smsID := insertPendingSms(t, tx, userID, nil, nil, &simID)

	if n := claim(t, q, other, smsID); n != 0 {
		t.Fatalf("device without the addressed sim must not claim, got %d affected rows", n)
	}
}

// 5а. Адресат офлайн, но всё ещё наш — это НЕ "потерян" (requested_device_lost смотрит
// только на существование/владение, is_online не участвует, см. FindPendingSmsForUser).
// Другое устройство того же аккаунта не должно суметь перехватить эту SMS, пока адресат
// просто не в сети: она обязана ждать его возврата, а не уехать соседу.
func TestClaim_RequestedDeviceOffline_OtherDeviceRejected(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	addressee := insertDevice(t, tx, &userID)
	other := insertDevice(t, tx, &userID)
	setOnline(t, tx, addressee, false)
	setOnline(t, tx, other, true)
	smsID := insertPendingSms(t, tx, userID, &addressee, nil, nil)

	if n := claim(t, q, other, smsID); n != 0 {
		t.Fatalf("online device must not steal an sms addressed to an offline-but-owned device, got %d affected rows", n)
	}

	if n := claim(t, q, addressee, smsID); n != 1 {
		t.Fatalf("the addressee itself must still be able to claim its own sms, got %d affected rows", n)
	}
}

// 6. Первый отчёт фиксирует SMS только за устройством, которому она ВЫДАНА: у ничьей SMS
// requested_device_id остаётся NULL, и авторизоваться первому on_device больше не по чему.
func TestUpdateSmsDeviceTook_FirstReportRequiresAssignment(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	assigned := insertDevice(t, tx, &userID)
	stranger := insertDevice(t, tx, &userID)
	smsID := insertPendingSms(t, tx, userID, nil, &assigned, nil)

	report := func(deviceID uuid.UUID) {
		t.Helper()
		// Ноль строк — штатный отказ: SMS этому устройству не выдана.
		if _, err := q.UpdateSmsDeviceTook(context.Background(), sqlcdb.UpdateSmsDeviceTookParams{
			DeviceTookID: uuid.NullUUID{UUID: deviceID, Valid: true},
			Status:       "on_device",
			ID:           smsID,
		}); err != nil && !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("update device took: %v", err)
		}
	}

	report(stranger)
	if status, _, took := readSms(t, tx, smsID); took.Valid || status != "pending" {
		t.Fatalf("unassigned device must not take the sms: status=%q took=%v", status, took)
	}

	report(assigned)
	status, _, took := readSms(t, tx, smsID)
	if status != "on_device" || !took.Valid || took.UUID != assigned {
		t.Fatalf("assigned device must take the sms: status=%q took=%v", status, took)
	}
}

// 7. Гейт: при заполненной ёмкости новая SMS телефону не достаётся.
func TestClaim_FullCapacity_Rejected(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userID)
	setCapacity(t, tx, deviceID, 2)
	assignSms(t, tx, userID, deviceID, "pending")
	assignSms(t, tx, userID, deviceID, "on_device")

	smsID := insertPendingSms(t, tx, userID, nil, nil, nil)
	if n := claim(t, q, deviceID, smsID); n != 0 {
		t.Fatalf("claim must be rejected when capacity is full, got %d affected rows", n)
	}
}

// 8. pending считается занятым местом наравне с on_device — иначе гейт слеп к залпу.
func TestClaim_PendingOccupiesSlot(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userID)
	setCapacity(t, tx, deviceID, 1)
	assignSms(t, tx, userID, deviceID, "pending")

	smsID := insertPendingSms(t, tx, userID, nil, nil, nil)
	if n := claim(t, q, deviceID, smsID); n != 0 {
		t.Fatalf("pending must occupy a slot, got %d affected rows", n)
	}
}

// 9. sent освобождает место: ёмкость считает только pending и on_device.
func TestClaim_SentFreesSlot(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userID)
	setCapacity(t, tx, deviceID, 1)
	assignSms(t, tx, userID, deviceID, "sent")

	smsID := insertPendingSms(t, tx, userID, nil, nil, nil)
	if n := claim(t, q, deviceID, smsID); n != 1 {
		t.Fatalf("sent must free the slot, got %d affected rows", n)
	}
}

// 10. Переотправка уже выданного проходит при полной ёмкости: место уже занято этой же
// SMS, и требовать под неё второе означало бы навсегда запереть телефон с полной очередью.
func TestClaim_ReDispatchIgnoresFullCapacity(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userID)
	setCapacity(t, tx, deviceID, 1)
	smsID := assignSms(t, tx, userID, deviceID, "pending")

	if n := claim(t, q, deviceID, smsID); n != 1 {
		t.Fatalf("re-dispatch of an already assigned sms must pass the gate, got %d", n)
	}
}

// 11. Ёмкость считается по устройству, а не по аккаунту: сосед не отнимает места.
func TestClaim_CapacityIsPerDevice(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	busy := insertDevice(t, tx, &userID)
	free := insertDevice(t, tx, &userID)
	setCapacity(t, tx, busy, 1)
	setCapacity(t, tx, free, 1)
	assignSms(t, tx, userID, busy, "pending")

	smsID := insertPendingSms(t, tx, userID, nil, nil, nil)
	if n := claim(t, q, free, smsID); n != 1 {
		t.Fatalf("a free device must claim regardless of its neighbour, got %d", n)
	}
}

// 12а. Бронь без handed_at пересматриваема ПОЛНОСТЬЮ (§6, §8): проход может отдать её
// не только исходному держателю, а любому кандидату — телефон о ней ещё не знает,
// риска дубля нет. Это то же поведение, что даёт FindPendingSmsForUser (branch 2).
func TestClaim_UnhandedAssignedToAnotherDevice_CanBeReassigned(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	holder := insertDevice(t, tx, &userID)
	other := insertDevice(t, tx, &userID)
	smsID := assignSms(t, tx, userID, holder, "pending") // handed_at пуст

	if n := claim(t, q, other, smsID); n != 1 {
		t.Fatalf("unhanded reservation must be reassignable to another candidate, got %d", n)
	}

	_, assigned, _ := readSms(t, tx, smsID)
	if !assigned.Valid || assigned.UUID != other {
		t.Fatalf("assigned_device_id must move to the new claimant %s, got %v", other, assigned)
	}
}

// 12б. С проставленным handed_at телефон, возможно, уже получил задачу — отдавать её
// другому означает риск дубля (§16), и чужой claim должен быть отвергнут.
func TestClaim_HandedAssignedToAnotherDevice_Rejected(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	holder := insertDevice(t, tx, &userID)
	other := insertDevice(t, tx, &userID)
	smsID := assignSms(t, tx, userID, holder, "pending")
	setHanded(t, tx, smsID)

	if n := claim(t, q, other, smsID); n != 0 {
		t.Fatalf("sms already handed to another device must not be claimed, got %d", n)
	}
}

// 13. Выборка не отдаёт кандидата при полной ёмкости — иначе клейм отказывал бы вхолостую.
// Место занимает on_device-SMS: сама она кандидатом быть не может (выборка берёт только
// pending), поэтому единственный кандидат — новая ничья, и её обязан отсечь гейт.
func TestFindPending_FullCapacity_ReturnsNothing(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userID)
	setCapacity(t, tx, deviceID, 1)
	assignSms(t, tx, userID, deviceID, "on_device")
	insertPendingSms(t, tx, userID, nil, nil, nil)

	_, err := q.FindPendingSmsForDevice(context.Background(), sqlcdb.FindPendingSmsForDeviceParams{
		UserID: userID, DeviceID: deviceID,
	})
	if !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("expected no candidate when capacity is full, got err=%v", err)
	}
}

// 14. Уже выданное этому телефону выбирается при полной ёмкости — это путь переотправки.
func TestFindPending_ReDispatchAtFullCapacity(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userID)
	setCapacity(t, tx, deviceID, 1)
	smsID := assignSms(t, tx, userID, deviceID, "pending")

	row, err := q.FindPendingSmsForDevice(context.Background(), sqlcdb.FindPendingSmsForDeviceParams{
		UserID: userID, DeviceID: deviceID,
	})
	if err != nil {
		t.Fatalf("expected the already-assigned sms to be selectable, got %v", err)
	}
	if row.ID != smsID {
		t.Fatalf("expected sms %s, got %s", smsID, row.ID)
	}
}

// 15. Выборка не отдаёт SMS, выданную соседнему телефону: иначе одна такая в голове
// очереди при LIMIT 1 навсегда перекрывала бы доступ ко всем остальным.
func TestFindPending_AssignedToAnotherDevice_Skipped(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	holder := insertDevice(t, tx, &userID)
	other := insertDevice(t, tx, &userID)
	assignSms(t, tx, userID, holder, "pending")

	_, err := q.FindPendingSmsForDevice(context.Background(), sqlcdb.FindPendingSmsForDeviceParams{
		UserID: userID, DeviceID: other,
	})
	if !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("sms held by another device must not be selectable, got err=%v", err)
	}
}

// 16. "reassign" снимает и пожелание, и выдачу — иначе SMS осталась бы прибитой к телефону.
func TestUnbind_ReassignClearsAssignment(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userID)
	smsID := assignSms(t, tx, userID, deviceID, "pending")

	if err := q.ClearDeviceIDForPendingSms(context.Background(), sqlcdb.ClearDeviceIDForPendingSmsParams{
		RequestedDeviceID: uuid.NullUUID{UUID: deviceID, Valid: true}, UserID: userID,
	}); err != nil {
		t.Fatalf("clear: %v", err)
	}

	var assigned uuid.NullUUID
	if err := tx.QueryRow(`SELECT assigned_device_id FROM sms WHERE id = $1`, smsID).Scan(&assigned); err != nil {
		t.Fatalf("read: %v", err)
	}
	if assigned.Valid {
		t.Fatalf("assigned_device_id must be cleared, got %v", assigned.UUID)
	}
}

// 17. DeviceHasAnySms видит выданное: иначе устройство удалится физически, и ON DELETE
// SET NULL молча превратит cancel/hold обратно в reassign.
func TestDeviceHasAnySms_SeesAssigned(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userID)
	assignSms(t, tx, userID, deviceID, "pending")

	has, err := q.DeviceHasAnySms(context.Background(), uuid.NullUUID{UUID: deviceID, Valid: true})
	if err != nil {
		t.Fatalf("has any: %v", err)
	}
	if !has {
		t.Fatal("device with an assigned sms must be reported as having sms")
	}
}

// SIM физически вынута (device_id обнулён, как ReleaseSim) — ещё ничья, не "ушла".
// Другое СВОЁ устройство не должно суметь перехватить эту SMS: якорь в подвесе, а не lost.
func TestClaim_SimInLimbo_NotClaimableByOtherOwnDevice(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	origDevice := insertDevice(t, tx, &userID)
	other := insertDevice(t, tx, &userID)
	simID := insertSim(t, tx, origDevice, 0)
	if _, err := tx.Exec(`UPDATE sims SET device_id = NULL WHERE id = $1`, simID); err != nil {
		t.Fatalf("release sim: %v", err)
	}
	smsID := insertPendingSms(t, tx, userID, nil, nil, &simID)

	if n := claim(t, q, other, smsID); n != 0 {
		t.Fatalf("sim in limbo must not release the sms to another own device, got %d affected rows", n)
	}
}

// SIM реально закрепилась за устройством ДРУГОГО аккаунта — тоггл включён (дефолт),
// hold деградирует до reassign, ровно текущее поведение.
func TestClaim_SimClaimedByAnotherAccount_DegradesWhenToggleOn(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	otherUserID := insertUser(t, tx)
	foreignDevice := insertDevice(t, tx, &otherUserID)
	simID := insertSim(t, tx, foreignDevice, 0)
	mine := insertDevice(t, tx, &userID)
	smsID := insertPendingSms(t, tx, userID, nil, nil, &simID)

	if n := claim(t, q, mine, smsID); n != 1 {
		t.Fatalf("toggle on (default) must degrade to reassign, got %d affected rows", n)
	}
}

// То же самое, но тоггл выключен — SMS обязана продолжать ждать эту SIM бессрочно.
func TestClaim_SimClaimedByAnotherAccount_WaitsWhenToggleOff(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	otherUserID := insertUser(t, tx)
	foreignDevice := insertDevice(t, tx, &otherUserID)
	simID := insertSim(t, tx, foreignDevice, 0)
	mine := insertDevice(t, tx, &userID)
	setHoldDegrade(t, tx, userID, false)
	smsID := insertPendingSms(t, tx, userID, nil, nil, &simID)

	if n := claim(t, q, mine, smsID); n != 0 {
		t.Fatalf("toggle off must keep waiting for the sim, got %d affected rows", n)
	}
}

// Симметрично для голого устройства: отвязано, ещё не заявлено никем — не lost, hold ждёт.
func TestClaim_DeviceInLimbo_NotClaimableByOtherOwnDevice(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	unbound := insertDevice(t, tx, nil)
	other := insertDevice(t, tx, &userID)
	smsID := insertPendingSms(t, tx, userID, &unbound, nil, nil)

	if n := claim(t, q, other, smsID); n != 0 {
		t.Fatalf("device in limbo must not release the sms to another own device, got %d affected rows", n)
	}
}

func TestClaim_DeviceClaimedByAnotherAccount_DegradesWhenToggleOn(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	otherUserID := insertUser(t, tx)
	foreignDevice := insertDevice(t, tx, &otherUserID)
	mine := insertDevice(t, tx, &userID)
	smsID := insertPendingSms(t, tx, userID, &foreignDevice, nil, nil)

	if n := claim(t, q, mine, smsID); n != 1 {
		t.Fatalf("toggle on (default) must degrade to reassign, got %d affected rows", n)
	}
}

func TestClaim_DeviceClaimedByAnotherAccount_WaitsWhenToggleOff(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	otherUserID := insertUser(t, tx)
	foreignDevice := insertDevice(t, tx, &otherUserID)
	mine := insertDevice(t, tx, &userID)
	setHoldDegrade(t, tx, userID, false)
	smsID := insertPendingSms(t, tx, userID, &foreignDevice, nil, nil)

	if n := claim(t, q, mine, smsID); n != 0 {
		t.Fatalf("toggle off must keep waiting for the device, got %d affected rows", n)
	}
}

func TestFindPendingOwnersAnchoredToDevice_ExcludesNewOwnerAndUnrelated(t *testing.T) {
	q, tx := newTestTx(t)
	oldOwner := insertUser(t, tx)
	newOwner := insertUser(t, tx)
	device := insertDevice(t, tx, nil) // "ничей" — как после отвязки, перед ребайндом

	insertPendingSms(t, tx, oldOwner, &device, nil, nil) // потерянный якорь: должен найтись
	insertPendingSms(t, tx, newOwner, &device, nil, nil) // уже у нового владельца — не «потерянный»

	owners, err := q.FindPendingOwnersAnchoredToDevice(context.Background(), sqlcdb.FindPendingOwnersAnchoredToDeviceParams{
		RequestedDeviceID: uuid.NullUUID{UUID: device, Valid: true},
		UserID:            newOwner,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(owners) != 1 || owners[0] != oldOwner {
		t.Fatalf("expected [%s], got %v", oldOwner, owners)
	}
}

func TestFindPendingOwnersAnchoredToSim_ExcludesNewOwner(t *testing.T) {
	q, tx := newTestTx(t)
	oldOwner := insertUser(t, tx)
	newOwner := insertUser(t, tx)
	device := insertDevice(t, tx, &newOwner)
	sim := insertSim(t, tx, device, 0)

	insertPendingSms(t, tx, oldOwner, nil, nil, &sim) // потерянный SIM-якорь: должен найтись

	owners, err := q.FindPendingOwnersAnchoredToSim(context.Background(), sqlcdb.FindPendingOwnersAnchoredToSimParams{
		RequestedSimID: uuid.NullUUID{UUID: sim, Valid: true},
		UserID:         newOwner,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(owners) != 1 || owners[0] != oldOwner {
		t.Fatalf("expected [%s], got %v", oldOwner, owners)
	}
}

// Positive claim fixtures explicitly establish a ready, live connection. Tests for
// readiness rejection use raw params and never call this helper.
func claimParams(t *testing.T, q *sqlcdb.Queries, deviceID, smsID uuid.UUID) sqlcdb.ClaimSmsForDeviceParams {
	t.Helper()
	ctx := context.Background()
	conn := uuid.New()
	if err := q.Heartbeat(ctx, "test-fixture"); err != nil {
		t.Fatal(err)
	}
	if err := q.SetDeviceOnline(ctx, sqlcdb.SetDeviceOnlineParams{ID: deviceID, OnlineConnID: uuid.NullUUID{UUID: conn, Valid: true}, OnlineInstanceID: sql.NullString{String: "test-fixture", Valid: true}}); err != nil {
		t.Fatal(err)
	}
	d, err := q.FindDeviceByIDRaw(ctx, deviceID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.MarkDeviceReady(ctx, sqlcdb.MarkDeviceReadyParams{DeviceID: deviceID, UserID: d.UserID, ConnID: uuid.NullUUID{UUID: conn, Valid: true}, InstanceID: sql.NullString{String: "test-fixture", Valid: true}}); err != nil {
		t.Fatal(err)
	}
	return sqlcdb.ClaimSmsForDeviceParams{AssignedDeviceID: uuid.NullUUID{UUID: deviceID, Valid: true}, ID: smsID, UserID: d.UserID.UUID, ConnID: uuid.NullUUID{UUID: conn, Valid: true}}
}
