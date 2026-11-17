package dispatch

import (
	"context"
	"sync"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common/metrics"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common/telemetry"
	"github.com/PavelShe11/SmsGateway/backend/utils/logger"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
)

// Трейсер пакета — им пользуется и delivery.go.
var tracer = otel.Tracer("github.com/PavelShe11/SmsGateway/backend/internal/infra/inbound/dispatch")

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
	EnqueueUndelivered(context.Context) error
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
	store        TaskStore
	runner       PassRunner
	log          *zap.Logger
	pollInterval time.Duration
	leaseFor     time.Duration

	wake   chan struct{}
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewWorker создаёт воркер и сразу запускает пул и тикер.
func NewWorker(store TaskStore, runner PassRunner, log *zap.Logger, workerCount int, pollInterval, leaseFor time.Duration) *Worker {
	ctx, cancel := context.WithCancel(context.Background())
	w := &Worker{
		store:        store,
		runner:       runner,
		log:          log.Named("dispatch-worker"),
		pollInterval: pollInterval,
		leaseFor:     leaseFor,
		wake:         make(chan struct{}, workerCount),
		ctx:          ctx,
		cancel:       cancel,
	}
	for range workerCount {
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
	ticker := time.NewTicker(w.pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-w.ctx.Done():
			return
		case <-ticker.C:
			w.recoverUndelivered()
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

	task, err := w.store.Claim(ctx, w.leaseFor)
	if err != nil {
		w.log.Warn("claim dispatch task failed", zap.Error(err))
		return false
	}
	if task == nil {
		return false
	}
	w.nudge() // в таблице может быть ещё — будим соседа, пока сами заняты проходом

	err = w.runPass(ctx, task)
	w.recordTaskResult(ctx, task, err)
	return true
}

func (w *Worker) runPass(ctx context.Context, task *entity.DispatchTask) error {
	// Проход — свой трейс со ссылкой на трейс триггера, а не дочерний спан: задача одна на
	// несколько триггеров, и родителем прохода ни один из них не является.
	passCtx, span := tracer.Start(ctx, "dispatch.pass",
		trace.WithNewRoot(),
		trace.WithLinks(trace.LinkFromContext(telemetry.WithTraceParent(ctx, task.TraceParent))),
		trace.WithAttributes(
			attribute.String("user_id", task.UserID.String()),
			attribute.Int("attempt", int(task.Attempts)),
		))
	passCtx, cancel := context.WithTimeout(passCtx, w.leaseFor)
	start := time.Now()
	err := w.runner.RunPass(passCtx, task.UserID)
	cancel()
	result := "ok"
	if err != nil {
		result = "error"
		span.RecordError(err)
		span.SetStatus(codes.Error, "dispatch pass failed")
	}
	metrics.DispatchPassDuration.WithLabelValues(result).Observe(time.Since(start).Seconds())
	span.End()

	if err != nil {
		retryIn := retryDelay(task.Attempts)
		w.log.Error("dispatch pass failed", append([]zap.Field{
			zap.String("user_id", task.UserID.String()),
			zap.Int32("attempt", task.Attempts),
			zap.Duration("retry_in", retryIn),
			zap.Error(err),
		}, logger.Trace(passCtx)...)...)
	}
	return err
}

func (w *Worker) recordTaskResult(ctx context.Context, task *entity.DispatchTask, passErr error) {
	if passErr != nil {
		retryIn := retryDelay(task.Attempts)
		if err := w.store.Fail(ctx, task.ID, passErr.Error(), retryIn); err != nil {
			// Строка останется running и вернётся в работу по истечении аренды.
			w.log.Warn("record dispatch task failure failed", zap.Error(err))
		}
		return
	}
	if err := w.store.Complete(ctx, task.ID); err != nil {
		// То же: по истечении аренды проход повторится — он идемпотентен.
		w.log.Warn("complete dispatch task failed", zap.Error(err))
	}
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

func (w *Worker) recoverUndelivered() {
	if err := w.store.EnqueueUndelivered(w.ctx); err != nil {
		w.log.Warn("recover undelivered tasks failed", zap.Error(err))
	}
	w.nudge()
}
