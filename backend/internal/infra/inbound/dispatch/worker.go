package dispatch

import (
	"context"
	"sync"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

const (
	// ponytail: размер пула — константа. Каждый воркер на время прохода держит одно
	// соединение из пула в 20 (postgres.NewDB), так что проходы занимают не больше
	// пятой его части. Выносить в конфиг вместе с размером пула.
	passWorkers = 4

	// Тикер подбирает то, что не покрыто толчком: повторы по расписанию, задачи с
	// истёкшей арендой и поставленные другим инстансом.
	pollInterval = time.Second

	// Аренда — она же предел длительности прохода: по её истечении проход отменяется,
	// поэтому исполнитель, у которого задачу перехватили, сам уже не работает.
	leaseFor = time.Minute
)

// retryDelays — пауза перед следующей попыткой после провала попытки n. Предела числа
// попыток нет: после конца списка действует последнее значение.
var retryDelays = []time.Duration{
	time.Second,
	5 * time.Second,
	30 * time.Second,
	2 * time.Minute,
	10 * time.Minute,
}

func retryDelay(attempt int32) time.Duration {
	return retryDelays[min(max(int(attempt)-1, 0), len(retryDelays)-1)]
}

// TaskStore — очередь задач на проход глазами воркера.
type TaskStore interface {
	Enqueue(ctx context.Context, userID uuid.UUID) error
	Claim(ctx context.Context, lease time.Duration) (*entity.DispatchTask, error)
	Complete(ctx context.Context, id uuid.UUID) error
	Fail(ctx context.Context, id uuid.UUID, lastError string, retryIn time.Duration) error
}

// PassRunner — часть service.DispatchService, нужная воркеру.
type PassRunner interface {
	RunPass(ctx context.Context, userID uuid.UUID) error
}

// Worker исполняет задачи на проход фиксированным пулом: число одновременных проходов
// на инстансе не зависит от частоты триггеров.
type Worker struct {
	store  TaskStore
	runner PassRunner
	log    *zap.Logger

	wake   chan struct{}
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewWorker создаёт воркер и сразу запускает пул и тикер.
func NewWorker(store TaskStore, runner PassRunner, log *zap.Logger) *Worker {
	ctx, cancel := context.WithCancel(context.Background())
	w := &Worker{
		store:  store,
		runner: runner,
		log:    log.Named("dispatch-worker"),
		wake:   make(chan struct{}, passWorkers),
		ctx:    ctx,
		cancel: cancel,
	}
	for range passWorkers {
		w.wg.Add(1)
		go w.loop()
	}
	w.wg.Add(1)
	go w.tick()
	return w
}

// Enqueue только вставляет задачу и воркеры не будит: вызывающий может быть внутри
// транзакции, а до её коммита задача никому не видна. Будит Wake — после коммита.
func (w *Worker) Enqueue(ctx context.Context, userID uuid.UUID) error {
	return w.store.Enqueue(ctx, userID)
}

// Wake будит воркеры этого инстанса: обычный путь от триггера до прохода не ждёт тикера.
func (w *Worker) Wake() { w.nudge() }

func (w *Worker) nudge() {
	select {
	case w.wake <- struct{}{}:
	default: // буфер полон — будить больше некого
	}
}

func (w *Worker) tick() {
	defer w.wg.Done()
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-w.ctx.Done():
			return
		case <-ticker.C:
			w.nudge()
		}
	}
}

func (w *Worker) loop() {
	defer w.wg.Done()
	for {
		select {
		case <-w.ctx.Done():
			return
		case <-w.wake:
		}
		for w.ctx.Err() == nil && w.runOne() {
		}
	}
}

// runOne берёт и исполняет одну задачу. false — брать нечего или база недоступна:
// воркер засыпает до следующего толчка или тика.
func (w *Worker) runOne() bool {
	// Контекст отвязан от отмены: взятая задача доводится до конца и при остановке
	// инстанса, иначе она висела бы в running до истечения аренды.
	ctx := context.WithoutCancel(w.ctx)

	task, err := w.store.Claim(ctx, leaseFor)
	if err != nil {
		w.log.Warn("claim dispatch task failed", zap.Error(err))
		return false
	}
	if task == nil {
		return false
	}
	w.nudge() // в таблице может быть ещё — будим соседа, пока сами заняты проходом

	passCtx, cancel := context.WithTimeout(ctx, leaseFor)
	err = w.runner.RunPass(passCtx, task.UserID)
	cancel()

	if err != nil {
		retryIn := retryDelay(task.Attempts)
		w.log.Error("dispatch pass failed",
			zap.String("user_id", task.UserID.String()),
			zap.Int32("attempt", task.Attempts),
			zap.Duration("retry_in", retryIn),
			zap.Error(err))
		if err := w.store.Fail(ctx, task.ID, err.Error(), retryIn); err != nil {
			// Строка останется running и вернётся в работу по истечении аренды.
			w.log.Warn("record dispatch task failure failed", zap.Error(err))
		}
		return true
	}
	if err := w.store.Complete(ctx, task.ID); err != nil {
		// То же: по истечении аренды проход повторится — он идемпотентен.
		w.log.Warn("complete dispatch task failed", zap.Error(err))
	}
	return true
}

func (w *Worker) Close(ctx context.Context) error {
	w.cancel()
	done := make(chan struct{})
	go func() {
		w.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
