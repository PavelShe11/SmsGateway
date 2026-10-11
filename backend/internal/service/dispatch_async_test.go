package service

import (
	"context"
	"errors"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// ctxTasks — DispatchTaskEnqueuer, запоминающий состояние контекста на момент постановки.
type ctxTasks struct {
	calls  int
	wakes  int
	ctxErr error
	err    error
}

func (c *ctxTasks) Wake() { c.wakes++ }

func (c *ctxTasks) Enqueue(ctx context.Context, _ uuid.UUID) error {
	c.calls++
	c.ctxErr = ctx.Err()
	return c.err
}

// failingTx — Transactor, у которого транзакция не состоялась: упал BEGIN, лок или коммит.
type failingTx struct{ err error }

func (f failingTx) Do(context.Context, func(ctx context.Context) error) error {
	return f.err
}

// Триггер приходит с контекстом запроса. Клиент, оборвавший соединение сразу после
// создания SMS, не должен оставить её без задачи на проход.
func TestDispatchForUser_EnqueuesEvenWhenRequestContextIsCanceled(t *testing.T) {
	tasks := &ctxTasks{}
	svc := newSmsServiceForTest(t, smsServiceStubs{tasks: tasks})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	svc.DispatchForUser(ctx, uuid.New())

	if tasks.calls != 1 {
		t.Fatalf("task must be enqueued, got %d calls", tasks.calls)
	}
	if tasks.ctxErr != nil {
		t.Fatalf("enqueue must not inherit request cancellation, got %v", tasks.ctxErr)
	}
}

// Триггер без транзакции: задача вставлена — воркеры будятся сразу.
func TestDispatchForUser_WakesWorkersAfterEnqueue(t *testing.T) {
	tasks := &ctxTasks{}
	svc := newSmsServiceForTest(t, smsServiceStubs{tasks: tasks})

	svc.DispatchForUser(context.Background(), uuid.New())

	if tasks.calls != 1 || tasks.wakes != 1 {
		t.Fatalf("want one enqueue and one wake, got %d and %d", tasks.calls, tasks.wakes)
	}
}

// Вставка не удалась — будить воркеры незачем: задачи нет.
func TestDispatchForUser_DoesNotWakeWhenEnqueueFails(t *testing.T) {
	tasks := &ctxTasks{err: errors.New("db is down")}
	svc := newSmsServiceForTest(t, smsServiceStubs{tasks: tasks})

	svc.DispatchForUser(context.Background(), uuid.New())

	if tasks.wakes != 0 {
		t.Fatalf("workers must not be woken when nothing was enqueued, got %d wakes", tasks.wakes)
	}
}

// Постановка задачи не удалась — Send обязан вернуть ошибку, чтобы транзакция откатила
// и саму SMS: SMS без задачи на проход существовать не должна. Воркер при этом не будится.
func TestSend_FailsWhenEnqueueFails(t *testing.T) {
	enqueueErr := errors.New("db is down")
	tasks := &ctxTasks{err: enqueueErr}
	svc := NewSmsService(passTx{}, &fakeSmsRepoCreate{}, noopSender{}, nil, nil, noopEventPublisher{}, nil, tasks, zap.NewNop())

	id, err := svc.Send(context.Background(), uuid.New(), "hi", "+79990000000", nil, nil, nil)

	if !errors.Is(err, enqueueErr) {
		t.Fatalf("send must return the enqueue error so the transaction rolls back, got %v", err)
	}
	if id != uuid.Nil {
		t.Fatal("send must not return an sms id when the write was rolled back")
	}
	if tasks.wakes != 0 {
		t.Fatal("workers must not be woken when nothing was committed")
	}
}

// Проход не состоялся — воркер должен узнать об этом, чтобы поставить повтор. Заявок на
// доставку при этом быть не должно: выдавать было нечего.
func TestRunPass_ReturnsPassError(t *testing.T) {
	passErr := errors.New("lock user dispatch: connection reset")
	deliveries := &spyDeliveries{}
	signals := &spyPublisher{}
	svc := newDispatchServiceForTest(t, dispatchServiceStubs{
		tx: failingTx{err: passErr}, deliveries: deliveries, signals: signals,
	})

	err := svc.RunPass(context.Background(), uuid.New())

	if !errors.Is(err, passErr) {
		t.Fatalf("pass error must reach the worker, got %v", err)
	}
	if len(deliveries.triggered) != 0 || len(signals.published) != 0 {
		t.Fatal("failed pass must not schedule any delivery")
	}
}

// Заявка несёт только device_id, и воркер доставки заберёт весь хвост телефона одной
// выборкой — пять SMS одному локальному телефону не превращаются в пять заявок.
func TestDeliver_OneTriggerPerLocalDevice(t *testing.T) {
	deliveries := &spyDeliveries{}
	svc := newDispatchServiceForTest(t, dispatchServiceStubs{
		deliveries: deliveries,
		locator:    fakeLocator{local: map[uuid.UUID]bool{deviceID: true, otherDeviceID: true}},
	})

	svc.deliver(context.Background(), []assignment{
		{deviceID: deviceID, sms: &entity.Sms{ID: uuid.New()}},
		{deviceID: deviceID, sms: &entity.Sms{ID: uuid.New()}},
		{deviceID: otherDeviceID, sms: &entity.Sms{ID: uuid.New()}},
	})

	if len(deliveries.triggered) != 2 {
		t.Fatalf("got %d triggers, want one per device", len(deliveries.triggered))
	}
}
