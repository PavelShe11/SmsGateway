package service

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// Тесты границы транзакции в записи SMS. Все подставные зависимости пишут в один журнал,
// и по нему видно, что произошло внутри транзакции, а что — после коммита.

// logTx — Transactor, пишущий в журнал начало и исход транзакции.
type logTx struct{ order *callOrder }

func (l logTx) Do(ctx context.Context, fn func(ctx context.Context) error) error {
	l.order.record("begin")
	if err := fn(ctx); err != nil {
		l.order.record("rollback")
		return err
	}
	l.order.record("commit")
	return nil
}

type txSmsRepo struct {
	SmsRepository
	order   *callOrder
	sms     *entity.Sms // что отдаёт FindByID
	updated *entity.Sms // что возвращает запись статуса; nil — запись ничего не изменила
}

func (r *txSmsRepo) Create(_ context.Context, sms *entity.Sms) (*entity.Sms, error) {
	r.order.record("create")
	sms.ID = uuid.New()
	return sms, nil
}

func (r *txSmsRepo) FindByID(context.Context, uuid.UUID, uuid.UUID) (*entity.Sms, error) {
	return r.sms, nil
}

func (r *txSmsRepo) UpdateStatus(context.Context, uuid.UUID, uuid.UUID, entity.SmsStatus, *string) (*entity.Sms, error) {
	r.order.record("update")
	return r.updated, nil
}

func (r *txSmsRepo) UpdateDeviceTook(context.Context, uuid.UUID, uuid.UUID, *uuid.UUID, entity.SmsStatus, *string, *time.Time) (*entity.Sms, error) {
	r.order.record("update")
	return r.updated, nil
}

type txTasks struct {
	order *callOrder
	err   error
}

func (t *txTasks) Enqueue(context.Context, uuid.UUID) error {
	t.order.record("enqueue")
	return t.err
}

func (t *txTasks) Wake() { t.order.record("wake") }

type txWebhooks struct {
	order *callOrder
	err   error
	got   *entity.Sms
}

func (w *txWebhooks) EnqueueSms(_ context.Context, _ uuid.UUID, _ string, sms *entity.Sms) error {
	w.order.record("webhook")
	w.got = sms
	return w.err
}

func (w *txWebhooks) EnqueueDevice(context.Context, uuid.UUID, string, *entity.Device) error {
	return nil
}

type txFixture struct {
	order    *callOrder
	repo     *txSmsRepo
	tasks    *txTasks
	webhooks *txWebhooks
	owners   map[uuid.UUID]*uuid.UUID
	svc      *SmsService
}

func newTxFixture() *txFixture {
	order := &callOrder{}
	f := &txFixture{
		order:    order,
		repo:     &txSmsRepo{order: order},
		tasks:    &txTasks{order: order},
		webhooks: &txWebhooks{order: order},
		owners:   map[uuid.UUID]*uuid.UUID{},
	}
	f.svc = NewSmsService(logTx{order}, f.repo, noopSender{}, nil, &fakeDeviceLookup{owners: f.owners},
		f.webhooks, f.tasks, zap.NewNop())
	return f
}

func (f *txFixture) wantOrder(t *testing.T, want ...string) {
	t.Helper()
	if !reflect.DeepEqual(f.order.calls, want) {
		t.Fatalf("got  %v\nwant %v", f.order.calls, want)
	}
}

// --- Send ---

// SMS, задача и вебхук пишутся внутри транзакции; воркер и панель узнают о них после коммита.
func TestSend_WritesInsideTransactionAndNotifiesAfterCommit(t *testing.T) {
	f := newTxFixture()

	if _, err := f.svc.Send(context.Background(), uuid.New(), "hi", "+79990000000", nil, nil, nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	f.wantOrder(t, "begin", "create", "enqueue", "webhook", "commit", "wake")
}

// Вебхук не встал — транзакция откатывается, и наружу никто не оповещён.
func TestSend_WebhookFailureRollsBackAndNotifiesNobody(t *testing.T) {
	f := newTxFixture()
	f.webhooks.err = errors.New("db is down")

	_, err := f.svc.Send(context.Background(), uuid.New(), "hi", "+79990000000", nil, nil, nil)

	if !errors.Is(err, f.webhooks.err) {
		t.Fatalf("send must return the webhook error so the transaction rolls back, got %v", err)
	}
	f.wantOrder(t, "begin", "create", "enqueue", "webhook", "rollback")
}

// --- UpdateStatus ---

// Тело вебхука — то, что вернула запись, а не перечитанная или прежняя SMS.
func TestUpdateStatus_WebhookCarriesSmsReturnedByWrite(t *testing.T) {
	f := newTxFixture()
	id, owner := uuid.New(), uuid.New()
	f.repo.sms = &entity.Sms{Direction: entity.SmsDirectionOutgoing, ID: id, UserID: owner, Status: entity.SmsStatusPending}
	f.repo.updated = &entity.Sms{Direction: entity.SmsDirectionOutgoing, ID: id, UserID: owner, Status: entity.SmsStatusCanceled}

	if err := f.svc.UpdateStatus(context.Background(), id, owner, entity.SmsStatusCanceled, nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	f.wantOrder(t, "begin", "update", "webhook", "commit")
	if f.webhooks.got != f.repo.updated {
		t.Fatal("webhook must carry the sms returned by the write")
	}
}

// Вебхук не встал — смена статуса откатывается, панель не уведомляется.
func TestUpdateStatus_WebhookFailureRollsBack(t *testing.T) {
	f := newTxFixture()
	id, owner := uuid.New(), uuid.New()
	f.repo.sms = &entity.Sms{Direction: entity.SmsDirectionOutgoing, ID: id, UserID: owner, Status: entity.SmsStatusPending}
	f.repo.updated = &entity.Sms{Direction: entity.SmsDirectionOutgoing, ID: id, UserID: owner, Status: entity.SmsStatusCanceled}
	f.webhooks.err = errors.New("db is down")

	err := f.svc.UpdateStatus(context.Background(), id, owner, entity.SmsStatusCanceled, nil)

	if !errors.Is(err, f.webhooks.err) {
		t.Fatalf("update must return the webhook error so the transaction rolls back, got %v", err)
	}
	f.wantOrder(t, "begin", "update", "webhook", "rollback")
}

// --- UpdateDeviceTook ---

// deviceReport готовит отчёт устройства: SMS в статусе from, запись вернёт её в статусе to.
func (f *txFixture) deviceReport(from, to entity.SmsStatus) UpdateDeviceTookParams {
	smsID, deviceID, ownerID := uuid.New(), uuid.New(), uuid.New()
	f.repo.sms = &entity.Sms{Direction: entity.SmsDirectionOutgoing, ID: smsID, Status: from}
	f.repo.updated = &entity.Sms{Direction: entity.SmsDirectionOutgoing, ID: smsID, Status: to}
	f.owners[deviceID] = &ownerID
	return UpdateDeviceTookParams{SmsID: smsID, UserID: uuid.New(), DeviceID: deviceID, Status: to}
}

// Отчёт sent: статус, вебхук и задача на проход — одна транзакция; воркер и панель — после.
func TestUpdateDeviceTook_SentWritesInsideTransactionAndNotifiesAfterCommit(t *testing.T) {
	f := newTxFixture()
	params := f.deviceReport(entity.SmsStatusProcessing, entity.SmsStatusSent)

	if err := f.svc.UpdateDeviceTook(context.Background(), params); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	f.wantOrder(t, "begin", "update", "webhook", "enqueue", "commit", "wake")
	if f.webhooks.got != f.repo.updated {
		t.Fatal("webhook must carry the sms returned by the write")
	}
}

// processing места не освобождает: задача на проход не ставится, воркер не будится.
func TestUpdateDeviceTook_ProcessingDoesNotEnqueueOrWake(t *testing.T) {
	f := newTxFixture()
	params := f.deviceReport(entity.SmsStatusPending, entity.SmsStatusProcessing)

	if err := f.svc.UpdateDeviceTook(context.Background(), params); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	f.wantOrder(t, "begin", "update", "webhook", "commit")
}

// SMS этому устройству не выдана: запись ничего не изменила — ни вебхука, ни задачи, ни
// уведомлений, а устройство получает успех.
func TestUpdateDeviceTook_NotAssignedWritesAndNotifiesNothing(t *testing.T) {
	f := newTxFixture()
	params := f.deviceReport(entity.SmsStatusProcessing, entity.SmsStatusSent)
	f.repo.updated = nil

	if err := f.svc.UpdateDeviceTook(context.Background(), params); err != nil {
		t.Fatalf("a report for an sms not assigned to the device must not be an error, got %v", err)
	}

	f.wantOrder(t, "begin", "update", "commit")
}

func (w *txWebhooks) EnqueueDeviceInfoIfChanged(context.Context, uuid.UUID, *entity.Device, *entity.Device) error {
	return w.err
}
