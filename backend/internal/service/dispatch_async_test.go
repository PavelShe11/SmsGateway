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
	ctxErr error
	err    error
}

func (c *ctxTasks) Enqueue(ctx context.Context, _ uuid.UUID) error {
	c.calls++
	c.ctxErr = ctx.Err()
	return c.err
}

// failingTx — DispatchTx, у которого проход не состоялся: лок или транзакция упали.
type failingTx struct{ err error }

func (f failingTx) WithUserLock(context.Context, uuid.UUID, func(DispatchStore) error) error {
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

// Постановка задачи не удалась — SMS всё равно создана, и Send обязан ответить успехом:
// откатывать созданное из-за непоставленной задачи нечем.
func TestSend_SucceedsWhenEnqueueFails(t *testing.T) {
	tasks := &ctxTasks{err: errors.New("db is down")}
	svc := NewSmsService(&fakeSmsRepoCreate{}, noopSender{}, nil, nil, noopEventPublisher{}, nil, tasks, zap.NewNop())

	id, err := svc.Send(context.Background(), uuid.New(), "hi", "+79990000000", nil, nil, nil)

	if err != nil {
		t.Fatalf("send must succeed even if the task was not enqueued: %v", err)
	}
	if id == uuid.Nil {
		t.Fatal("send must return the created sms id")
	}
}

// Проход не состоялся — воркер должен узнать об этом, чтобы поставить повтор. Заявок на
// доставку при этом быть не должно: выдавать было нечего.
func TestRunPass_ReturnsPassError(t *testing.T) {
	passErr := errors.New("lock user dispatch: connection reset")
	deliveries := &spyDeliveries{}
	signals := &spyPublisher{}
	svc := newDispatchServiceForTest(t, dispatchServiceStubs{
		dispatchTx: failingTx{err: passErr}, deliveries: deliveries, signals: signals,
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
