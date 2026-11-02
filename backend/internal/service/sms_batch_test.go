package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// Тесты пакетного отчёта устройства. Журнал вызовов тот же, что в sms_tx_test.go: по нему
// видно, что вошло в транзакцию, а что случилось после коммита.

// batchRepo отвечает по sms_id: у каждого отчёта своё SMS и своя обновлённая строка.
type batchRepo struct {
	SmsRepository
	order    *callOrder
	byID     map[uuid.UUID]*entity.Sms // что отдаёт FindByID
	findErr  error
	statusAt *time.Time
	written  []uuid.UUID // порядок, в котором записаны строки
	onWrite  func()      // вызывается перед записью строки: тест отменяет контекст «посреди записи»
}

func (r *batchRepo) FindByID(_ context.Context, id, _ uuid.UUID) (*entity.Sms, error) {
	if r.findErr != nil {
		return nil, r.findErr
	}
	sms, ok := r.byID[id]
	if !ok {
		return nil, apperr.ErrNotFound
	}
	return sms, nil
}

func (r *batchRepo) UpdateDeviceTook(ctx context.Context, id, _ uuid.UUID, _ *uuid.UUID, status entity.SmsStatus, _ *string, statusAt *time.Time) (*entity.Sms, error) {
	r.statusAt = statusAt
	r.order.record("update")
	if r.onWrite != nil {
		r.onWrite()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r.written = append(r.written, id)
	return &entity.Sms{Direction: entity.SmsDirectionOutgoing, ID: id, Status: status}, nil
}

// idWebhooks падает на вебхуке одного заданного SMS.
type idWebhooks struct {
	order   *callOrder
	failFor uuid.UUID
}

func (w *idWebhooks) EnqueueSms(_ context.Context, _ uuid.UUID, _ string, sms *entity.Sms) error {
	w.order.record("webhook")
	if sms.ID == w.failFor {
		return errors.New("boom")
	}
	return nil
}

func (w *idWebhooks) EnqueueDevice(context.Context, uuid.UUID, string, *entity.Device) error {
	return nil
}

type batchFixture struct {
	order    *callOrder
	repo     *batchRepo
	hooks    *idWebhooks
	svc      *SmsService
	userID   uuid.UUID
	deviceID uuid.UUID
}

func newBatchFixture() *batchFixture {
	order := &callOrder{}
	deviceID, ownerID := uuid.New(), uuid.New()
	f := &batchFixture{
		order:    order,
		repo:     &batchRepo{order: order, byID: map[uuid.UUID]*entity.Sms{}},
		hooks:    &idWebhooks{order: order},
		userID:   uuid.New(),
		deviceID: deviceID,
	}
	owners := map[uuid.UUID]*uuid.UUID{deviceID: &ownerID}
	f.svc = NewSmsService(logTx{order}, f.repo, noopSender{}, nil, &fakeDeviceLookup{owners: owners},
		f.hooks, &txTasks{order: order}, zap.NewNop())
	return f
}

// report заводит SMS в статусе from и возвращает отчёт устройства о переходе в to.
func (f *batchFixture) report(id uuid.UUID, from, to entity.SmsStatus) DeviceReport {
	f.repo.byID[id] = &entity.Sms{Direction: entity.SmsDirectionOutgoing, ID: id, Status: from}
	return DeviceReport{SmsID: id, Status: to}
}

func (f *batchFixture) run(t *testing.T, reports ...DeviceReport) []error {
	t.Helper()
	errs, err := f.svc.UpdateDeviceTookBatch(context.Background(), f.userID, f.deviceID, reports)
	if err != nil {
		t.Fatalf("unexpected batch error: %v", err)
	}
	return errs
}

func count(calls []string, what string) int {
	n := 0
	for _, c := range calls {
		if c == what {
			n++
		}
	}
	return n
}

// Пачка — один коммит, одна задача на проход, одно пробуждение воркера и одно уведомление
// панели; вебхук — по одному на SMS. Строки пишутся по возрастанию sms_id: параллельная пачка
// или отмена из панели берут блокировки в том же порядке и не сцепляются в дедлок.
func TestUpdateDeviceTookBatch_OneTransactionOneTaskOneNotify(t *testing.T) {
	f := newBatchFixture()
	errs := f.run(t,
		f.report(uuid.UUID{3}, entity.SmsStatusProcessing, entity.SmsStatusSent),
		f.report(uuid.UUID{2}, entity.SmsStatusProcessing, entity.SmsStatusSent),
		f.report(uuid.UUID{1}, entity.SmsStatusPending, entity.SmsStatusProcessing),
	)

	for i, e := range errs {
		if e != nil {
			t.Errorf("report %d: unexpected error %v", i, e)
		}
	}
	want := []string{"begin", "update", "webhook", "update", "webhook", "update", "webhook", "enqueue", "commit", "wake"}
	if !slices.Equal(f.order.calls, want) {
		t.Fatalf("got  %v\nwant %v", f.order.calls, want)
	}
	if !slices.IsSortedFunc(f.repo.written, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) }) {
		t.Fatalf("rows must be written in sms_id order, got %v", f.repo.written)
	}
}

// Доменный отказ одного отчёта лежит в errs[i] и пачку не валит: остальные применяются.
func TestUpdateDeviceTookBatch_DomainRejectionDoesNotAbortTheRest(t *testing.T) {
	f := newBatchFixture()
	badSim := f.report(uuid.UUID{3}, entity.SmsStatusProcessing, entity.SmsStatusSent)
	badSim.SimID = new(string)
	*badSim.SimID = "not-a-uuid"

	errs := f.run(t,
		f.report(uuid.UUID{1}, entity.SmsStatusProcessing, entity.SmsStatusSent),
		f.report(uuid.UUID{2}, entity.SmsStatusSent, entity.SmsStatusProcessing), // назад по дереву
		badSim,
	)

	if errs[0] != nil || !errors.Is(errs[1], apperr.ErrInvalidSmsStatus) || !errors.Is(errs[2], apperr.ErrInvalidSimID) {
		t.Fatalf("got %v", errs)
	}
	want := []string{"begin", "update", "webhook", "enqueue", "commit", "wake"}
	if !slices.Equal(f.order.calls, want) {
		t.Fatalf("got  %v\nwant %v", f.order.calls, want)
	}
}

// Непредвиденная ошибка записи откатывает пачку, но отравленный отчёт не должен навсегда
// застопорить очередь агента: пачка повторяется по одному, и ошибка достаётся только ему.
func TestUpdateDeviceTookBatch_UnexpectedErrorIsIsolatedByPerItemRetry(t *testing.T) {
	f := newBatchFixture()
	bad := uuid.UUID{2}
	f.hooks.failFor = bad

	errs := f.run(t,
		f.report(uuid.UUID{1}, entity.SmsStatusProcessing, entity.SmsStatusSent),
		f.report(bad, entity.SmsStatusProcessing, entity.SmsStatusSent),
		f.report(uuid.UUID{3}, entity.SmsStatusProcessing, entity.SmsStatusSent),
	)

	if errs[0] != nil || errs[1] == nil || errs[2] != nil {
		t.Fatalf("only the poisoned report must fail, got %v", errs)
	}
	// Пачка откатилась; затем два здоровых отчёта прошли каждый в своей транзакции.
	if got := count(f.order.calls, "commit"); got != 2 {
		t.Errorf("commits = %d, want 2 (%v)", got, f.order.calls)
	}
	if got := count(f.order.calls, "rollback"); got != 2 {
		t.Errorf("rollbacks = %d, want 2: the batch and the poisoned report (%v)", got, f.order.calls)
	}
}

// Клиент ушёл (таймаут, обрыв) — это не сбой записи. Повтор по одному не нужен: он упал бы на
// каждом отчёте и завалил логи ошибками именно тогда, когда сервер и так перегружен.
func TestUpdateDeviceTookBatch_CanceledContextDoesNotRetryOneByOne(t *testing.T) {
	f := newBatchFixture()
	ctx, cancel := context.WithCancel(context.Background())
	f.repo.onWrite = cancel // клиент уходит посреди записи
	reports := []DeviceReport{
		f.report(uuid.UUID{1}, entity.SmsStatusProcessing, entity.SmsStatusSent),
		f.report(uuid.UUID{2}, entity.SmsStatusProcessing, entity.SmsStatusSent),
	}

	_, err := f.svc.UpdateDeviceTookBatch(ctx, f.userID, f.deviceID, reports)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
	if got := count(f.order.calls, "begin"); got != 1 {
		t.Fatalf("transactions = %d, want 1 (no per-item retry): %v", got, f.order.calls)
	}
}

// Контекст отменён до начала — читать и писать некому: ни чтений, ни транзакций.
func TestUpdateDeviceTookBatch_CanceledBeforeStartDoesNothing(t *testing.T) {
	f := newBatchFixture()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := f.svc.UpdateDeviceTookBatch(ctx, f.userID, f.deviceID,
		[]DeviceReport{f.report(uuid.UUID{1}, entity.SmsStatusProcessing, entity.SmsStatusSent)})

	if !errors.Is(err, context.Canceled) || len(f.order.calls) != 0 {
		t.Fatalf("err=%v calls=%v", err, f.order.calls)
	}
}

// Недоступная БД на чтении до транзакции — отказ всей пачки: ничего не записано, повтор безопасен.
func TestUpdateDeviceTookBatch_DBUnavailableFailsWholeBatch(t *testing.T) {
	f := newBatchFixture()
	f.repo.findErr = fmt.Errorf("%w: down", apperr.ErrDBUnavailable)

	_, err := f.svc.UpdateDeviceTookBatch(context.Background(), f.userID, f.deviceID,
		[]DeviceReport{f.report(uuid.UUID{1}, entity.SmsStatusProcessing, entity.SmsStatusSent)})

	if !errors.Is(err, apperr.ErrDBUnavailable) {
		t.Fatalf("got %v, want ErrDBUnavailable", err)
	}
	if len(f.order.calls) != 0 {
		t.Fatalf("nothing may be written or announced, got %v", f.order.calls)
	}
}

// Статус уже такой — писать нечего: ни транзакции, ни уведомлений.
func TestUpdateDeviceTookBatch_NothingToWriteSkipsTransaction(t *testing.T) {
	f := newBatchFixture()

	errs := f.run(t, f.report(uuid.UUID{1}, entity.SmsStatusSent, entity.SmsStatusSent))

	if errs[0] != nil || len(f.order.calls) != 0 {
		t.Fatalf("errs=%v calls=%v", errs, f.order.calls)
	}
}

func (*idWebhooks) EnqueueDeviceInfoIfChanged(context.Context, uuid.UUID, *entity.Device, *entity.Device) error {
	return nil
}

func TestUpdateDeviceTookBatchPreservesStatusEventTime(t *testing.T) {
	f := newBatchFixture()
	r := f.report(uuid.New(), entity.SmsStatusSent, entity.SmsStatusDelivered)
	event := time.Date(2026, 11, 2, 17, 20, 8, 123000000, time.UTC)
	r.StatusAt = &event
	errs := f.run(t, r)
	if errs[0] != nil {
		t.Fatal(errs[0])
	}
	if f.repo.statusAt == nil || !f.repo.statusAt.Equal(event) {
		t.Fatalf("event time lost: %v", f.repo.statusAt)
	}
}
