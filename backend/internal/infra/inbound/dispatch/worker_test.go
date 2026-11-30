package dispatch

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// fakeTaskStore — очередь задач в памяти: Enqueue кладёт задачу, Claim отдаёт по одной.
type fakeTaskStore struct {
	mu        sync.Mutex
	queue     []*entity.DispatchTask
	claimErr  error
	completed []uuid.UUID
	failed    []failedCall
	changed   chan struct{} // сигнал о каждом Complete/Fail
}

type failedCall struct {
	id        uuid.UUID
	lastError string
	retryIn   time.Duration
}

const (
	passWorkers  = 4
	pollInterval = time.Second
)

func newFakeTaskStore() *fakeTaskStore {
	return &fakeTaskStore{changed: make(chan struct{}, 64)}
}

func (s *fakeTaskStore) add(attempts int32) *entity.DispatchTask {
	s.mu.Lock()
	defer s.mu.Unlock()
	task := &entity.DispatchTask{ID: uuid.New(), UserID: uuid.New(), Attempts: attempts}
	s.queue = append(s.queue, task)
	return task
}

func (s *fakeTaskStore) Enqueue(_ context.Context, userID uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.queue = append(s.queue, &entity.DispatchTask{ID: uuid.New(), UserID: userID, Attempts: 1})
	return nil
}

func (s *fakeTaskStore) Claim(context.Context, time.Duration) (*entity.DispatchTask, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.claimErr != nil {
		return nil, s.claimErr
	}
	if len(s.queue) == 0 {
		return nil, nil
	}
	task := s.queue[0]
	s.queue = s.queue[1:]
	return task, nil
}

func (s *fakeTaskStore) Complete(_ context.Context, id uuid.UUID) error {
	s.mu.Lock()
	s.completed = append(s.completed, id)
	s.mu.Unlock()
	s.changed <- struct{}{}
	return nil
}

func (s *fakeTaskStore) Fail(_ context.Context, id uuid.UUID, lastError string, retryIn time.Duration) error {
	s.mu.Lock()
	s.failed = append(s.failed, failedCall{id: id, lastError: lastError, retryIn: retryIn})
	s.mu.Unlock()
	s.changed <- struct{}{}
	return nil
}

// runnerFunc — PassRunner из функции.
type runnerFunc func(ctx context.Context, userID uuid.UUID) error

func (f runnerFunc) RunPass(ctx context.Context, userID uuid.UUID) error { return f(ctx, userID) }

func startedWorker(t *testing.T, store TaskStore, runner PassRunner) *Worker {
	t.Helper()
	w := NewWorker(store, runner, zap.NewNop(), passWorkers, pollInterval, time.Minute)
	t.Cleanup(func() { _ = w.Close(context.Background()) })
	return w
}

// Паузы растут до потолка и дальше не меняются: предела попыток нет.
func TestRetryDelay_GrowsToCeilingAndStays(t *testing.T) {
	cases := map[int32]time.Duration{
		0:    time.Second, // защита от нулевого счётчика
		1:    time.Second,
		2:    5 * time.Second,
		3:    30 * time.Second,
		4:    2 * time.Minute,
		5:    10 * time.Minute,
		6:    10 * time.Minute,
		1000: 10 * time.Minute,
	}
	for attempt, want := range cases {
		if got := retryDelay(attempt); got != want {
			t.Fatalf("attempt %d: got %v, want %v", attempt, got, want)
		}
	}
}

// Постановка сама воркеры не будит: вызывающий может быть внутри транзакции, и до её
// коммита задачу никто не увидит. Без Wake проход ждёт тикера.
func TestWorker_EnqueueAloneDoesNotWakeWorkers(t *testing.T) {
	store := newFakeTaskStore()
	ran := make(chan uuid.UUID, 1)
	w := startedWorker(t, store, runnerFunc(func(_ context.Context, userID uuid.UUID) error {
		ran <- userID
		return nil
	}))

	if err := w.Enqueue(context.Background(), uuid.New()); err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	select {
	case <-ran:
		t.Fatal("pass must not start before Wake or the ticker")
	case <-time.After(pollInterval / 4):
	}
}

// Обычный путь: после постановки вызывающий будит воркеры — проход начинается, не
// дожидаясь тикера.
func TestWorker_WakeRunsPassWithoutWaitingForTicker(t *testing.T) {
	store := newFakeTaskStore()
	ran := make(chan uuid.UUID, 1)
	w := startedWorker(t, store, runnerFunc(func(_ context.Context, userID uuid.UUID) error {
		ran <- userID
		return nil
	}))
	userID := uuid.New()

	if err := w.Enqueue(context.Background(), userID); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	w.Wake()

	select {
	case got := <-ran:
		if got != userID {
			t.Fatalf("pass must run for the enqueued user, got %s want %s", got, userID)
		}
	case <-time.After(pollInterval / 2):
		t.Fatal("pass must start on the nudge, well before the ticker fires")
	}
}

// Успешный проход — задача завершена, в журнал ничего не пишется.
func TestWorker_SuccessCompletesTask(t *testing.T) {
	store := newFakeTaskStore()
	task := store.add(1)
	startedWorker(t, store, runnerFunc(func(context.Context, uuid.UUID) error { return nil }))

	waitSignal(t, store.changed, "task was never finished")

	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.completed) != 1 || store.completed[0] != task.ID {
		t.Fatalf("successful pass must complete its task, got %v", store.completed)
	}
	if len(store.failed) != 0 {
		t.Fatalf("successful pass must not be recorded as failed: %+v", store.failed)
	}
}

// Упавший проход фиксируется с текстом ошибки и паузой, отвечающей номеру попытки.
func TestWorker_FailureRecordsErrorAndBackoff(t *testing.T) {
	store := newFakeTaskStore()
	task := store.add(3) // третья попытка
	startedWorker(t, store, runnerFunc(func(context.Context, uuid.UUID) error {
		return errors.New("db is down")
	}))

	waitSignal(t, store.changed, "failure was never recorded")

	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.completed) != 0 {
		t.Fatalf("failed pass must not complete its task: %v", store.completed)
	}
	if len(store.failed) != 1 {
		t.Fatalf("failed pass must be recorded once, got %d", len(store.failed))
	}
	got := store.failed[0]
	if got.id != task.ID || got.lastError != "db is down" || got.retryIn != 30*time.Second {
		t.Fatalf("got %+v, want task %s, error %q, retry in 30s", got, task.ID, "db is down")
	}
}

// Задач больше, чем воркеров — одновременно идёт не больше passWorkers проходов.
func TestWorker_ConcurrencyIsBoundedByPool(t *testing.T) {
	const tasks = passWorkers * 3
	store := newFakeTaskStore()
	for range tasks {
		store.add(1)
	}
	release := make(chan struct{})
	var running, maxRunning atomic.Int32
	var mu sync.Mutex

	startedWorker(t, store, runnerFunc(func(context.Context, uuid.UUID) error {
		now := running.Add(1)
		mu.Lock()
		if now > maxRunning.Load() {
			maxRunning.Store(now)
		}
		mu.Unlock()
		<-release
		running.Add(-1)
		return nil
	}))

	deadline := time.Now().Add(2 * pollInterval)
	for running.Load() < passWorkers && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := running.Load(); got != passWorkers {
		t.Fatalf("pool must fill up to %d parallel passes, got %d", passWorkers, got)
	}
	close(release)
	for range tasks {
		waitSignal(t, store.changed, "not all tasks finished")
	}
	if m := maxRunning.Load(); m > passWorkers {
		t.Fatalf("parallel passes must not exceed the pool (%d), got %d", passWorkers, m)
	}
}

// База недоступна — воркер ничего не исполняет и не падает: следующую попытку забора
// сделает тикер.
func TestWorker_ClaimErrorRunsNothing(t *testing.T) {
	store := newFakeTaskStore()
	store.claimErr = errors.New("connection refused")
	var calls atomic.Int32
	w := startedWorker(t, store, runnerFunc(func(context.Context, uuid.UUID) error {
		calls.Add(1)
		return nil
	}))

	w.nudge()
	time.Sleep(50 * time.Millisecond)

	if n := calls.Load(); n != 0 {
		t.Fatalf("no task claimed — no pass must run, got %d", n)
	}
}

// Остановка дожидается начатого прохода и доводит задачу до конца: иначе она висела
// бы в running до истечения аренды.
func TestWorker_CloseWaitsForInFlightPass(t *testing.T) {
	store := newFakeTaskStore()
	store.add(1)
	started := make(chan struct{})
	release := make(chan struct{})
	var passCtxErr error

	w := NewWorker(store, runnerFunc(func(ctx context.Context, _ uuid.UUID) error {
		close(started)
		<-release
		passCtxErr = ctx.Err()
		return nil
	}), zap.NewNop(), passWorkers, pollInterval, time.Minute)
	waitSignal(t, started, "pass never started")

	closed := make(chan error, 1)
	go func() { closed <- w.Close(context.Background()) }()

	select {
	case <-closed:
		t.Fatal("close must wait for the in-flight pass")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	select {
	case err := <-closed:
		if err != nil {
			t.Fatalf("close: %v", err)
		}
	case <-time.After(waitFor):
		t.Fatal("close never returned")
	}

	if passCtxErr != nil {
		t.Fatalf("in-flight pass must not be cancelled by shutdown, got %v", passCtxErr)
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.completed) != 1 {
		t.Fatalf("in-flight task must be completed on shutdown, got %v", store.completed)
	}
}

func (s *fakeTaskStore) EnqueueUndelivered(context.Context) error { return nil }

type recoveryTaskStore struct {
	*fakeTaskStore
	recoveryCalls int
	err           error
}

func (s *recoveryTaskStore) EnqueueUndelivered(context.Context) error {
	s.recoveryCalls++
	if s.err == nil {
		s.add(1)
	}
	return s.err
}
func TestRecoveryTickEnqueuesLostDeliveryBeforeWaking(t *testing.T) {
	store := &recoveryTaskStore{fakeTaskStore: newFakeTaskStore()}
	w := &Worker{store: store, ctx: context.Background(), wake: make(chan struct{}, 1), log: zap.NewNop()}
	w.recoverUndelivered()
	if store.recoveryCalls != 1 || len(store.queue) != 1 || len(w.wake) != 1 {
		t.Fatal("tick must restore persisted work and wake normal pass worker")
	}
	store.err = errors.New("db unavailable")
	w.recoverUndelivered()
	if store.recoveryCalls != 2 || len(store.queue) != 1 {
		t.Fatal("recovery error must not directly deliver")
	}
}
