package service

import (
	"bytes"
	"context"
	"sort"
	"strings"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/service/balancer"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// --- fakeStore: фейковый DispatchStore + Transactor для юнит-тестов раскладки. ---
//
// Устройства и их Queue/QueueCapacity — независимое, явно заданное состояние (через
// devices/devicesWithCapacity), а не производное от списка pending SMS: фейк проверяет
// логику assign()/eligibleFor() (гейт, раскладку, двусторонний пересчёт мест), а не
// точное совпадение SQL-подсчёта нагрузки с LIMIT — это уже забота интеграционных тестов
// на настоящей БД (TestDispatchPass_*).

type fakeDevice struct {
	id       uuid.UUID
	name     string
	capacity int32
	queue    int32
}

type deviceSpec struct {
	name     string
	capacity int32
}

// devices — набор устройств ёмкостью 10, занято 0 у каждого, в заданном порядке.
func devices(names ...string) []deviceSpec {
	specs := make([]deviceSpec, len(names))
	for i, n := range names {
		specs[i] = deviceSpec{name: n, capacity: 10}
	}
	return specs
}

// devicesWithCapacity — устройства с явной ёмкостью каждого. Map не гарантирует порядок
// перебора, а newFakeStore раздаёт id по позиции в specs (порядок обхода round_robin
// задан id, §4) — сортировка здесь только ради детерминизма самого теста, лейблу
// соответствует и алфавитный, и id-порядок.
func devicesWithCapacity(caps map[string]int32) []deviceSpec {
	specs := make([]deviceSpec, 0, len(caps))
	for name, capacity := range caps {
		specs = append(specs, deviceSpec{name: name, capacity: capacity})
	}
	sort.Slice(specs, func(i, j int) bool { return specs[i].name < specs[j].name })
	return specs
}

// pendingQueue — n ничьих pending SMS.
func pendingQueue(n int) []*PendingSms {
	out := make([]*PendingSms, n)
	for i := range out {
		out[i] = &PendingSms{Sms: &entity.Sms{ID: uuid.New(), Status: entity.SmsStatusPending}}
	}
	return out
}

type assignedRecord struct {
	smsID    uuid.UUID
	deviceID uuid.UUID
	name     string
}

type fakeStore struct {
	deliveryIDs []uuid.UUID
	userID      uuid.UUID
	devices     []*fakeDevice
	pending     []*PendingSms
	strategy    string

	assigned   []assignedRecord
	limitAsked int32
	lockTaken  bool
	locked     bool
	stateSaved bool

	rotation      balancer.Rotation
	nativeWeight  balancer.NativeWeight
	smoothWeights balancer.SmoothWeights
}

// Id проставляется по позиции в specs, а не случайно: порядок обхода round_robin задан
// id (§4), и тесты вроде "АБВАБ" утверждают порядок обхода по МЕТКЕ устройства — только
// возрастающий id по позиции делает эту метку и порядок обхода одним и тем же.
func newFakeStore(specs []deviceSpec, pending []*PendingSms, strategy string) *fakeStore {
	s := &fakeStore{userID: uuid.New(), strategy: strategy, pending: pending}
	for i, spec := range specs {
		var id uuid.UUID
		id[len(id)-1] = byte(i + 1)
		s.devices = append(s.devices, &fakeDevice{id: id, name: spec.name, capacity: spec.capacity})
	}
	return s
}

func (s *fakeStore) deviceByName(name string) *fakeDevice {
	for _, d := range s.devices {
		if d.name == name {
			return d
		}
	}
	return nil
}

func (s *fakeStore) deviceNameByID(id uuid.UUID) string {
	for _, d := range s.devices {
		if d.id == id {
			return d.name
		}
	}
	return ""
}

func (s *fakeStore) addPending(n int) {
	s.pending = append(s.pending, pendingQueue(n)...)
}

// addRevisableSms — pending SMS, уже выданная устройству name, но с пустым HandedAt:
// бронь пересматриваема (§6), и проход обязан суметь и вернуть её место прежнему
// получателю, и заново её разложить в рамках того же прохода.
func (s *fakeStore) addRevisableSms(name string) {
	deviceID := s.deviceByName(name).id
	s.pending = append(s.pending, &PendingSms{Sms: &entity.Sms{
		ID:               uuid.New(),
		Status:           entity.SmsStatusPending,
		AssignedDeviceID: &deviceID,
	}})
}

func (s *fakeStore) assignedNames() string {
	var sb strings.Builder
	for _, a := range s.assigned {
		sb.WriteString(a.name)
	}
	return sb.String()
}

// --- Transactor ---

// Do — «транзакция» фейка: лок аккаунта живёт до её конца, как pg_advisory_xact_lock.
func (s *fakeStore) Do(ctx context.Context, fn func(ctx context.Context) error) error {
	err := fn(ctx)
	s.locked = false
	return err
}

// --- DispatchStore ---

func (s *fakeStore) LockUser(ctx context.Context, userID uuid.UUID) error {
	s.lockTaken = true
	s.locked = true
	return nil
}

// Candidates отдаёт устройства отсортированными по id — тот же контракт, что и
// FindBalancerCandidates (ORDER BY d.id ASC, §4): round_robin полагается на этот порядок,
// а не сортирует сам.
func (s *fakeStore) Candidates(ctx context.Context, userID uuid.UUID) ([]*entity.Device, error) {
	out := make([]*entity.Device, len(s.devices))
	for i, d := range s.devices {
		out[i] = &entity.Device{ID: d.id, Name: d.name, QueueCapacity: d.capacity, Queue: d.queue, OnlineConnID: &d.id}
	}
	sort.Slice(out, func(i, j int) bool {
		return bytes.Compare(out[i].ID[:], out[j].ID[:]) < 0
	})
	return out, nil
}

func (s *fakeStore) PendingQueue(ctx context.Context, userID uuid.UUID, limit int32) ([]*PendingSms, error) {
	s.limitAsked = limit
	n := int(limit)
	if n > len(s.pending) {
		n = len(s.pending)
	}
	if n < 0 {
		n = 0
	}
	out := make([]*PendingSms, n)
	copy(out, s.pending[:n])
	return out, nil
}

func (s *fakeStore) Claim(ctx context.Context, userID, smsID, deviceID, connID uuid.UUID) (bool, error) {
	s.assigned = append(s.assigned, assignedRecord{smsID: smsID, deviceID: deviceID, name: s.deviceNameByID(deviceID)})
	return true, nil
}

func (s *fakeStore) Strategy(ctx context.Context, userID uuid.UUID) (string, error) {
	return s.strategy, nil
}

func (s *fakeStore) LoadRotation(ctx context.Context, userID uuid.UUID) (balancer.Rotation, error) {
	return s.rotation, nil
}

func (s *fakeStore) SaveRotation(ctx context.Context, userID uuid.UUID, st balancer.Rotation) error {
	s.rotation = st
	s.stateSaved = true
	return nil
}

func (s *fakeStore) LoadNativeWeight(ctx context.Context, userID uuid.UUID) (balancer.NativeWeight, error) {
	return s.nativeWeight, nil
}

func (s *fakeStore) SaveNativeWeight(ctx context.Context, userID uuid.UUID, st balancer.NativeWeight) error {
	s.nativeWeight = st
	s.stateSaved = true
	return nil
}

func (s *fakeStore) LoadSmoothWeights(ctx context.Context, userID uuid.UUID) (balancer.SmoothWeights, error) {
	return s.smoothWeights, nil
}

func (s *fakeStore) SaveSmoothWeights(ctx context.Context, userID uuid.UUID, st balancer.SmoothWeights) error {
	s.smoothWeights = st
	s.stateSaved = true
	return nil
}

// --- sender fakes ---

type noopSender struct{}

func (noopSender) SendSmsTask(context.Context, uuid.UUID, uuid.UUID, *entity.Sms) error { return nil }

// recordingSender записывает вызовы — нужен тестам доставки (dispatch_deliver_test.go),
// которым важен сам факт и число записей в сокет.
type recordingSender struct {
	sent []*entity.Sms
}

func (r *recordingSender) SendSmsTask(_ context.Context, _, _ uuid.UUID, sms *entity.Sms) error {
	r.sent = append(r.sent, sms)
	return nil
}

// alwaysLocalLocator — «все устройства этого инстанса», нужен там, где сама
// локальность/удалённость (Task 4) не входит в предмет теста: раскладка стадии 1
// проверяется здесь, а не маршрутизация между инстансами (см. dispatch_deliver_test.go).
type alwaysLocalLocator struct{}

func (alwaysLocalLocator) Get(id uuid.UUID) (uuid.UUID, bool) { return id, true }

// Проход в сокет не пишет — он оставляет заявку в очереди доставки, поэтому вместо
// sender'а тестам стадии 1 нужен DeliveryScheduler: alwaysLocalLocator отправляет туда
// каждое устройство, получившее выдачу.
func newTestDispatchService(store *fakeStore) *DispatchService {
	return newTestDispatchServiceWithDeliveries(store, &spyDeliveries{})
}

func newTestDispatchServiceWithDeliveries(store *fakeStore, deliveries *spyDeliveries) *DispatchService {
	deliveries.store = store
	return NewDispatchService(store, store, alwaysLocalLocator{}, nil, deliveries, zap.NewNop())
}

// mustRunPass — проход напрямую, как его зовёт воркер задач.
func mustRunPass(t *testing.T, svc *DispatchService, userID uuid.UUID) {
	t.Helper()
	if err := svc.RunPass(context.Background(), userID); err != nil {
		t.Fatalf("pass failed: %v", err)
	}
}

// --- tests ---

// Обещание §3 «А, Б, В, А, Б» — то, ради чего внешний цикл идёт по SMS, а не по
// телефонам. При цикле по телефонам первый забился бы доверху и получилось бы «А,А,А,А».
func TestRunPass_SpreadsBatchAcrossDevices(t *testing.T) {
	store := newFakeStore(
		devices("А", "Б", "В"), // ёмкость 10, занято 0 у каждого
		pendingQueue(5),        // пять ничьих SMS
		balancer.RoundRobin,
	)
	svc := newTestDispatchService(store)

	mustRunPass(t, svc, store.userID)

	if got := store.assignedNames(); got != "АБВАБ" {
		t.Fatalf("пачка должна разойтись по кругу, got %s", got)
	}
}

// LIMIT равен сумме свободных мест: раздаётся ровно столько, сколько влезает сейчас,
// а остальное остаётся ничьим — запас гибкости тратить авансом незачем (§3).
func TestRunPass_TakesOnlyWhatFits(t *testing.T) {
	store := newFakeStore(devicesWithCapacity(map[string]int32{"А": 2, "Б": 1}), pendingQueue(10), balancer.RoundRobin)
	svc := newTestDispatchService(store)

	mustRunPass(t, svc, store.userID)

	if got := store.limitAsked; got != 3 {
		t.Fatalf("LIMIT должен равняться сумме свободных мест (3), got %d", got)
	}
	if n := len(store.assigned); n != 3 {
		t.Fatalf("выдано должно быть ровно 3, got %d", n)
	}
}

// Гейт уменьшает свободные места по-настоящему, и это видит уже следующая SMS того же
// прохода — иначе залп из двадцати SMS весь уехал бы одному телефону.
func TestRunPass_GateSeesOwnAssignments(t *testing.T) {
	store := newFakeStore(devicesWithCapacity(map[string]int32{"А": 2}), pendingQueue(10), balancer.Random)
	svc := newTestDispatchService(store)

	mustRunPass(t, svc, store.userID)

	if n := len(store.assigned); n != 2 {
		t.Fatalf("сверх ёмкости выдавать нельзя, got %d", n)
	}
}

// Пересчёт двусторонний: место, отобранное у А, возвращается А. Без этого А до конца
// прохода числится занятым SMS, которая уже уехала к Б.
func TestRunPass_ReturnsSlotToPreviousHolder(t *testing.T) {
	store := newFakeStore(devicesWithCapacity(map[string]int32{"А": 1, "Б": 1}), nil, balancer.LeastLoaded)
	// Одна SMS уже выдана А, но handed_at пуст — бронь пересматриваема.
	store.addRevisableSms("А")
	store.addPending(1)
	svc := newTestDispatchService(store)

	mustRunPass(t, svc, store.userID)

	if n := len(store.assigned); n != 2 {
		t.Fatalf("после возврата места у А обе SMS должны разместиться, got %d", n)
	}
}

// Ничего не разместилось — состояние стратегии не двигается: ходов не было (§4).
func TestRunPass_NoAssignmentsLeavesStateUntouched(t *testing.T) {
	store := newFakeStore(devicesWithCapacity(map[string]int32{"А": 0}), pendingQueue(5), balancer.RoundRobin)
	svc := newTestDispatchService(store)

	mustRunPass(t, svc, store.userID)

	if store.stateSaved {
		t.Fatal("без единой выдачи сохранять состояние не за что")
	}
}

// Проход обязан идти под локом: без него round_robin не работает в принципе.
func TestRunPass_TakesUserLock(t *testing.T) {
	store := newFakeStore(devices("А"), pendingQueue(1), balancer.RoundRobin)
	svc := newTestDispatchService(store)

	mustRunPass(t, svc, store.userID)

	if !store.lockTaken {
		t.Fatal("проход должен идти под advisory-локом аккаунта (§7)")
	}
}

// Адресованная SMS идёт в обход балансировщика целиком (§4): её выдача не должна
// двигать ротацию round_robin, иначе следующая ничья SMS того же прохода уехала бы не
// по кругу "А, Б, В", а с перекосом на адресованный трафик.
func TestRunPass_AddressedSmsDoesNotAdvanceRotation(t *testing.T) {
	store := newFakeStore(devices("А", "Б", "В"), nil, balancer.RoundRobin)
	addressee := store.deviceByName("Б").id
	store.pending = []*PendingSms{
		{Sms: &entity.Sms{ID: uuid.New(), Status: entity.SmsStatusPending, RequestedDeviceID: &addressee}},
	}
	store.addPending(2) // две ничьих следом

	svc := newTestDispatchService(store)
	mustRunPass(t, svc, store.userID)

	// Адресованная уходит своему телефону (Б), ротация не сдвинута — обе ничьих идут
	// по кругу с начала: А, потом Б. Без фикса первая ничья уехала бы В (круг после Б).
	if got := store.assignedNames(); got != "БАБ" {
		t.Fatalf("адресованная не должна двигать ротацию, got %s", got)
	}
}

// Офлайн-устройство не входит в candidates (FindBalancerCandidates фильтрует is_online,
// §7) — адресованная на него SMS остаётся в очереди до его возврата (§19), а ничьи SMS
// того же прохода продолжают распределяться балансировщиком как ни в чём не бывало:
// один недоступный адресат не останавливает раскладку остальных.
func TestRunPass_AddressedToOfflineDeviceWaitsWhileFreeSmsIsBalanced(t *testing.T) {
	store := newFakeStore(devices("А", "Б"), nil, balancer.RoundRobin)
	offline := uuid.New() // не в store.devices — офлайн-устройство кандидатом не стало
	store.pending = []*PendingSms{
		{Sms: &entity.Sms{ID: uuid.New(), Status: entity.SmsStatusPending, RequestedDeviceID: &offline}},
	}
	store.addPending(2) // две ничьих следом

	svc := newTestDispatchService(store)
	mustRunPass(t, svc, store.userID)

	if got := store.assignedNames(); got != "АБ" {
		t.Fatalf("адресованная на офлайн-устройство должна ждать, ничьи — разложиться по кругу, got %s", got)
	}
}

// Заявка на доставку — ВНЕ лока: под ним разрешены только выборка, подсчёт мест и
// фиксация (§7). Раньше времени поставленная заявка привела бы воркера доставки к
// выдаче, которая ещё не закоммичена.
func TestRunPass_SchedulesDeliveryAfterCommit(t *testing.T) {
	store := newFakeStore(devices("А"), pendingQueue(1), balancer.RoundRobin)
	deliveries := &spyDeliveries{}
	svc := newTestDispatchServiceWithDeliveries(store, deliveries)

	mustRunPass(t, svc, store.userID)

	if !deliveries.triggeredAfterCommit {
		t.Fatal("заявка на доставку должна ставиться после закрытия транзакции прохода")
	}
}

func (s *fakeStore) DeliveryDevices(context.Context, uuid.UUID) ([]uuid.UUID, error) {
	ids := append([]uuid.UUID{}, s.deliveryIDs...)
	for _, a := range s.assigned {
		ids = append(ids, a.deviceID)
	}
	return ids, nil
}
