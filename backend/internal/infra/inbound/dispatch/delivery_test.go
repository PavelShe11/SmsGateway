package dispatch

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

const waitFor = 2 * time.Second

func startedQueue(t *testing.T, deliver func(context.Context, uuid.UUID)) *DeliveryQueue {
	t.Helper()
	q := NewDeliveryQueue(deliver, zap.NewNop())
	t.Cleanup(func() { _ = q.Close(context.Background()) })
	return q
}

func waitSignal(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(waitFor):
		t.Fatalf("timeout: %s", what)
	}
}

// Заявки на одно устройство, пришедшие до начала его обработки, схлопываются в одну:
// исполнитель всё равно заберёт весь хвост телефона одной выборкой.
func TestDeliveryQueue_CollapsesTriggersBeforeProcessing(t *testing.T) {
	deviceID := uuid.New()
	busy := make(chan struct{}, deliveryWorkers)
	hold := make(chan struct{})
	release := sync.OnceFunc(func() { close(hold) })
	var calls atomic.Int32
	done := make(chan struct{}, 5)

	q := startedQueue(t, func(_ context.Context, id uuid.UUID) {
		if id != deviceID {
			busy <- struct{}{}
			<-hold
			return
		}
		calls.Add(1)
		done <- struct{}{}
	})
	t.Cleanup(release) // при провале до release воркеры иначе не отпустят Close

	// Занимаем весь пул другими устройствами: заявки ниже гарантированно лягут в
	// очередь раньше, чем до них дойдёт воркер.
	for range deliveryWorkers {
		q.Trigger(context.Background(), uuid.New())
	}
	for range deliveryWorkers {
		waitSignal(t, busy, "pool never filled")
	}
	for range 5 {
		q.Trigger(context.Background(), deviceID)
	}
	release()

	waitSignal(t, done, "delivery never ran")
	time.Sleep(50 * time.Millisecond) // дать шанс лишним запускам, если они есть
	if n := calls.Load(); n != 1 {
		t.Fatalf("five triggers before processing must collapse into one run, got %d", n)
	}
}

// Заявка, пришедшая ВО ВРЕМЯ обработки, даёт ровно один повторный запуск после неё —
// сколько бы таких заявок ни было, — и никогда не идёт параллельно с первым.
func TestDeliveryQueue_TriggerDuringProcessingRerunsOnce(t *testing.T) {
	deviceID := uuid.New()
	started := make(chan struct{}, 8)
	release := make(chan struct{})
	var calls, running, maxRunning atomic.Int32

	q := startedQueue(t, func(context.Context, uuid.UUID) {
		if now := running.Add(1); now > maxRunning.Load() {
			maxRunning.Store(now)
		}
		calls.Add(1)
		started <- struct{}{}
		<-release
		running.Add(-1)
	})

	q.Trigger(context.Background(), deviceID)
	waitSignal(t, started, "first run never started")
	for range 3 {
		q.Trigger(context.Background(), deviceID) // все три приходят, пока первый запуск ещё идёт
	}
	release <- struct{}{}
	waitSignal(t, started, "rerun never started")
	release <- struct{}{}

	time.Sleep(50 * time.Millisecond)
	if n := calls.Load(); n != 2 {
		t.Fatalf("triggers during processing must give exactly one rerun, got %d runs", n)
	}
	if m := maxRunning.Load(); m != 1 {
		t.Fatalf("one device must never be served by two workers at once, got %d", m)
	}
}

// Разные устройства обслуживаются параллельно, но не шире пула: число горутин доставки
// не зависит от числа заявок.
func TestDeliveryQueue_ConcurrencyIsBoundedByPool(t *testing.T) {
	const devices = deliveryWorkers * 3
	release := make(chan struct{})
	var running, maxRunning atomic.Int32
	var mu sync.Mutex
	var wg sync.WaitGroup
	wg.Add(devices)

	q := startedQueue(t, func(context.Context, uuid.UUID) {
		now := running.Add(1)
		mu.Lock()
		if now > maxRunning.Load() {
			maxRunning.Store(now)
		}
		mu.Unlock()
		<-release
		running.Add(-1)
		wg.Done()
	})

	for range devices {
		q.Trigger(context.Background(), uuid.New())
	}
	// Ждём, пока пул заполнится, и только потом отпускаем.
	deadline := time.Now().Add(waitFor)
	for running.Load() < deliveryWorkers && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := running.Load(); got != deliveryWorkers {
		t.Fatalf("pool must fill up to %d parallel deliveries, got %d", deliveryWorkers, got)
	}
	close(release)
	wg.Wait()

	if m := maxRunning.Load(); m > deliveryWorkers {
		t.Fatalf("parallel deliveries must not exceed the pool (%d), got %d", deliveryWorkers, m)
	}
}

// Остановка: новые заявки воркеры не берут, Close возвращается.
func TestDeliveryQueue_CloseStopsWorkers(t *testing.T) {
	var calls atomic.Int32
	q := NewDeliveryQueue(func(context.Context, uuid.UUID) { calls.Add(1) }, zap.NewNop())

	ctx, cancel := context.WithTimeout(context.Background(), waitFor)
	defer cancel()
	if err := q.Close(ctx); err != nil {
		t.Fatalf("close must return once workers are idle: %v", err)
	}

	q.Trigger(context.Background(), uuid.New())
	time.Sleep(50 * time.Millisecond)
	if n := calls.Load(); n != 0 {
		t.Fatalf("stopped queue must not start new deliveries, got %d", n)
	}
}
