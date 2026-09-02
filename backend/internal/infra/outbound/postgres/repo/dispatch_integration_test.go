package repo

import (
	"bytes"
	"context"
	"database/sql"
	"os"
	"sort"
	"testing"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestFindBalancerCandidates_OnlyOnlineAndActive(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)

	online := insertDevice(t, tx, &userID)
	offline := insertDevice(t, tx, &userID)
	inactive := insertDevice(t, tx, &userID)
	setOnline(t, tx, online, true)
	setOnline(t, tx, offline, false)
	setOnline(t, tx, inactive, true)
	setActive(t, tx, inactive, false)

	rows, err := q.FindBalancerCandidates(context.Background(), uuid.NullUUID{UUID: userID, Valid: true})
	if err != nil {
		t.Fatalf("candidates: %v", err)
	}
	if len(rows) != 1 || rows[0].ID != online {
		t.Fatalf("кандидат только один — онлайн и активный, got %d строк", len(rows))
	}
}

// Порядок обхода round_robin задан id (§4; имя ничем не ограничено и редактируется, id —
// PK), и отдаётся он уже отсортированным — стратегия сортировать не должна.
func TestFindBalancerCandidates_OrderedByID(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)

	var ids []uuid.UUID
	for i := 0; i < 3; i++ {
		id := insertDevice(t, tx, &userID)
		setOnline(t, tx, id, true)
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		return bytes.Compare(ids[i][:], ids[j][:]) < 0
	})

	rows, err := q.FindBalancerCandidates(context.Background(), uuid.NullUUID{UUID: userID, Valid: true})
	if err != nil {
		t.Fatalf("candidates: %v", err)
	}
	if len(rows) != 3 || rows[0].ID != ids[0] || rows[1].ID != ids[1] || rows[2].ID != ids[2] {
		t.Fatalf("кандидаты должны прийти по id, got %v want %v", rows, ids)
	}
}

// queue — та же метрика, что у гейта §2: выдано и не отчитано sent/send_error.
// sent место освобождает, processing — нет.
func TestFindBalancerCandidates_QueueCountsAssignedNotReported(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userID)
	setOnline(t, tx, deviceID, true)

	assignSms(t, tx, userID, deviceID, "pending")
	assignSms(t, tx, userID, deviceID, "processing")
	assignSms(t, tx, userID, deviceID, "sent")

	rows, _ := q.FindBalancerCandidates(context.Background(), uuid.NullUUID{UUID: userID, Valid: true})
	if rows[0].Queue != 2 {
		t.Fatalf("занято должно быть 2 (pending+processing), got %d", rows[0].Queue)
	}
}

// FIFO по всему аккаунту, а не внутри каждого телефона, и ровно столько строк,
// сколько влезает в парк прямо сейчас.
func TestFindPendingSmsForUser_FifoAndLimit(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)

	var ids []uuid.UUID
	for i := 0; i < 5; i++ {
		ids = append(ids, insertPendingSmsAt(t, tx, userID, time.Now().Add(time.Duration(i)*time.Second)))
	}

	rows, err := q.FindPendingSmsForUser(context.Background(),
		sqlcdb.FindPendingSmsForUserParams{UserID: userID, Limit: 3})
	if err != nil {
		t.Fatalf("queue: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("LIMIT должен ограничить выборку тремя, got %d", len(rows))
	}
	for i := range rows {
		if rows[i].ID != ids[i] {
			t.Fatalf("порядок должен быть FIFO по created_at, позиция %d разошлась", i)
		}
	}
}

// Три ветки §6. Граница по handed_at — единственное, что отделяет «отобрать безопасно»
// от «отбирать нельзя».
func TestFindPendingSmsForUser_RevisableBranches(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	mine := insertDevice(t, tx, &userID)
	foreignUser := insertUser(t, tx)
	foreign := insertDevice(t, tx, &foreignUser)

	unassigned := insertPendingSms(t, tx, userID, nil, nil, nil)
	assignedUnhanded := assignSms(t, tx, userID, mine, "pending")
	assignedHanded := assignSms(t, tx, userID, mine, "pending")
	setHanded(t, tx, assignedHanded)
	lostDevice := assignSms(t, tx, userID, foreign, "pending")
	setHanded(t, tx, lostDevice)

	rows, _ := q.FindPendingSmsForUser(context.Background(),
		sqlcdb.FindPendingSmsForUserParams{UserID: userID, Limit: 100})

	got := map[uuid.UUID]bool{}
	for _, r := range rows {
		got[r.ID] = true
	}
	if !got[unassigned] {
		t.Fatal("невыданная SMS должна попадать в подбор")
	}
	if !got[assignedUnhanded] {
		t.Fatal("выданная без handed_at — бронь, пересматривается")
	}
	if got[assignedHanded] {
		t.Fatal("выданная своему телефону с handed_at отбираться не должна — риск дубля")
	}
	if !got[lostDevice] {
		t.Fatal("выданная чужому устройству перехватывается даже после handed_at (§19)")
	}
}

// Гейт не пускает сверх ёмкости — и это единственное, что удерживает залп из двадцати
// SMS от того, чтобы уехать одному телефону.
func TestClaimSmsForDevice_GateStopsAtCapacity(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userID)
	setCapacity(t, tx, deviceID, 1)

	assignSms(t, tx, userID, deviceID, "pending") // место занято
	smsID := insertPendingSms(t, tx, userID, nil, nil, nil)

	n, err := q.ClaimSmsForDevice(context.Background(),
		sqlcdb.ClaimSmsForDeviceParams{AssignedDeviceID: uuid.NullUUID{UUID: deviceID, Valid: true}, ID: smsID})
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	if n != 0 {
		t.Fatal("гейт должен отказать: свободных мест нет")
	}
}

// Пересмотр собственной брони на полной ёмкости: SMS не должна считать саму себя
// занятым местом, иначе телефон ровно на ёмкости не смог бы перезабрать свою задачу.
func TestClaimSmsForDevice_ExcludesItselfFromGateCount(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userID)
	setCapacity(t, tx, deviceID, 1)

	smsID := assignSms(t, tx, userID, deviceID, "pending") // handed_at пуст

	n, err := q.ClaimSmsForDevice(context.Background(),
		sqlcdb.ClaimSmsForDeviceParams{AssignedDeviceID: uuid.NullUUID{UUID: deviceID, Valid: true}, ID: smsID})
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	if n != 1 {
		t.Fatal("собственная бронь должна переподтверждаться и на полной ёмкости")
	}
}

// Условие фиксации обязано совпадать с предикатом подбора (§8): иначе проход отберёт
// SMS в SELECT, а UPDATE откажет, и она будет молча пропускаться каждым проходом.
func TestClaimSmsForDevice_MirrorsSelectPredicate(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userID)
	setOnline(t, tx, deviceID, true)
	setCapacity(t, tx, deviceID, 100)

	for i := 0; i < 5; i++ {
		insertPendingSms(t, tx, userID, nil, nil, nil)
	}
	rows, _ := q.FindPendingSmsForUser(context.Background(),
		sqlcdb.FindPendingSmsForUserParams{UserID: userID, Limit: 100})

	for _, r := range rows {
		n, err := q.ClaimSmsForDevice(context.Background(),
			sqlcdb.ClaimSmsForDeviceParams{AssignedDeviceID: uuid.NullUUID{UUID: deviceID, Valid: true}, ID: r.ID})
		if err != nil {
			t.Fatalf("claim: %v", err)
		}
		if n != 1 {
			t.Fatalf("SMS %s прошла подбор, но не прошла фиксацию — предикаты разошлись", r.ID)
		}
	}
}

// assigned_at ставится вместе с выдачей — иначе залипшую SMS нечем диагностировать.
func TestClaimSmsForDevice_SetsAssignedAt(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userID)
	smsID := insertPendingSms(t, tx, userID, nil, nil, nil)

	if _, err := q.ClaimSmsForDevice(context.Background(),
		sqlcdb.ClaimSmsForDeviceParams{AssignedDeviceID: uuid.NullUUID{UUID: deviceID, Valid: true}, ID: smsID}); err != nil {
		t.Fatalf("claim: %v", err)
	}

	var assignedAt any
	if err := tx.QueryRow(`SELECT assigned_at FROM sms WHERE id = $1`, smsID).Scan(&assignedAt); err != nil {
		t.Fatalf("read: %v", err)
	}
	if assignedAt == nil {
		t.Fatal("assigned_at должен проставиться вместе с выдачей")
	}
}

// Пометку ставит ровно один — на этом держится «в сокет пишет один инстанс».
func TestMarkSmsHanded_OnlyOnce(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userID)
	smsID := assignSms(t, tx, userID, deviceID, "pending")

	first, _ := q.MarkSmsHanded(context.Background(),
		sqlcdb.MarkSmsHandedParams{ID: smsID, AssignedDeviceID: uuid.NullUUID{UUID: deviceID, Valid: true}})
	second, _ := q.MarkSmsHanded(context.Background(),
		sqlcdb.MarkSmsHandedParams{ID: smsID, AssignedDeviceID: uuid.NullUUID{UUID: deviceID, Valid: true}})

	if first != 1 || second != 0 {
		t.Fatalf("пометку ставит ровно один: got %d и %d", first, second)
	}
}

func TestUnmarkSmsHanded_ReturnsToPool(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userID)
	setOnline(t, tx, deviceID, true)
	smsID := assignSms(t, tx, userID, deviceID, "pending")
	setHanded(t, tx, smsID)

	if err := q.UnmarkSmsHanded(context.Background(),
		sqlcdb.UnmarkSmsHandedParams{ID: smsID, AssignedDeviceID: uuid.NullUUID{UUID: deviceID, Valid: true}}); err != nil {
		t.Fatalf("unmark: %v", err)
	}

	rows, _ := q.FindPendingSmsForUser(context.Background(),
		sqlcdb.FindPendingSmsForUserParams{UserID: userID, Limit: 100})
	if len(rows) != 1 || rows[0].ID != smsID {
		t.Fatal("после снятия пометки SMS возвращается в общий подбор")
	}
}

// Переотправка берёт только то, что телефон, возможно, уже видел.
func TestFindHandedSmsForDevice_OnlyHanded(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userID)

	handed := assignSms(t, tx, userID, deviceID, "pending")
	setHanded(t, tx, handed)
	assignSms(t, tx, userID, deviceID, "pending") // без пометки

	rows, err := q.FindSmsForDevice(context.Background(), sqlcdb.FindSmsForDeviceParams{
		AssignedDeviceID: uuid.NullUUID{UUID: deviceID, Valid: true}, Handed: true,
	})
	if err != nil {
		t.Fatalf("handed: %v", err)
	}
	if len(rows) != 1 || rows[0].ID != handed {
		t.Fatalf("переотправляется только помеченное, got %d строк", len(rows))
	}
}

// Лок — требование корректности ротации, а не оптимизация: два параллельных прохода по
// одному аккаунту прочитали бы одну закладку и оба сдвинули её на одну позицию.
// Здесь проверяется само свойство взаимного исключения.
func TestLockUserDispatch_SerializesPassesForSameUser(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set — integration test skipped")
	}
	db, _ := sql.Open("pgx", dsn)
	defer db.Close()

	userID := uuid.New()
	first, _ := db.Begin()
	defer first.Rollback()
	if err := sqlcdb.New(first).LockUserDispatch(context.Background(), userID.String()); err != nil {
		t.Fatalf("первый лок должен взяться: %v", err)
	}

	blocked := make(chan struct{})
	go func() {
		second, _ := db.Begin()
		defer second.Rollback()
		_ = sqlcdb.New(second).LockUserDispatch(context.Background(), userID.String())
		close(blocked)
	}()

	select {
	case <-blocked:
		t.Fatal("второй проход по тому же аккаунту не должен пройти лок, пока держит первый")
	case <-time.After(300 * time.Millisecond):
	}

	_ = first.Rollback() // лок снимается сам
	select {
	case <-blocked:
	case <-time.After(2 * time.Second):
		t.Fatal("после отката первой транзакции лок должен освободиться сам")
	}
}

// Ключ строится из UUID: без replace дефис в первых 16 символах ломает приведение к
// bit(64) — та самая опечатка, что осталась в §7.
func TestLockUserDispatch_AcceptsAnyUUID(t *testing.T) {
	q, _ := newTestTx(t)
	for i := 0; i < 50; i++ {
		if err := q.LockUserDispatch(context.Background(), uuid.New().String()); err != nil {
			t.Fatalf("ключ лока должен строиться из любого UUID: %v", err)
		}
	}
}
