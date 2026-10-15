package dispatch

import (
	"context"
	"sync"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
)

// ponytail: размер пула — константа. Каждый воркер на время записи держит сокет
// (дедлайн 10s, controller.writeDeadline) и по одному соединению с БД на запрос.
// Выносить в конфиг, если появится инстанс с другим размером пула соединений.
const deliveryWorkers = 8

type keyState uint8

const (
	stateQueued  keyState = iota + 1 // ждёт воркера
	stateRunning                     // воркер работает
	stateRerun                       // воркер работает, после него нужен ещё один заход
)

// DeliveryQueue — очередь заявок «доставь зафиксированное этому устройству» (стадии 2–3,
// docs/sms-dispatch-design.md §7). Хранит только идентификаторы: что именно доставлять,
// исполнитель перечитывает из БД, поэтому заявки на одно устройство схлопываются без
// потери данных, а потерянная заявка равна потерянному NOTIFY.
type DeliveryQueue struct {
	deliver func(ctx context.Context, deviceID uuid.UUID)
	log     *zap.Logger

	mu      sync.Mutex
	state   map[uuid.UUID]keyState
	pending []uuid.UUID
	// parents — спан, ради которого поставлена заявка: доставка станет его дочерним спаном.
	// Заявки на одно устройство схлопываются, и родителем остаётся последний.
	parents map[uuid.UUID]trace.SpanContext

	wake   chan struct{}
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewDeliveryQueue создаёт очередь и сразу запускает воркеры.
func NewDeliveryQueue(deliver func(ctx context.Context, deviceID uuid.UUID), log *zap.Logger) *DeliveryQueue {
	ctx, cancel := context.WithCancel(context.Background())
	q := &DeliveryQueue{
		deliver: deliver,
		log:     log.Named("delivery-queue"),
		state:   make(map[uuid.UUID]keyState),
		parents: make(map[uuid.UUID]trace.SpanContext),
		wake:    make(chan struct{}, deliveryWorkers),
		ctx:     ctx,
		cancel:  cancel,
	}
	for range deliveryWorkers {
		q.wg.Add(1)
		go q.loop()
	}
	return q
}

// Trigger не блокируется и не отказывает: размер очереди ограничен числом разных
// устройств с незавершённой доставкой, а не частотой заявок.
// Len — устройства, ждущие воркера; те, что сейчас в работе, не считаются.
func (q *DeliveryQueue) Len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.pending)
}

func (q *DeliveryQueue) Trigger(ctx context.Context, deviceID uuid.UUID) {
	q.mu.Lock()
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		q.parents[deviceID] = sc
	}
	switch q.state[deviceID] {
	case 0:
		q.state[deviceID] = stateQueued
		q.pending = append(q.pending, deviceID)
	case stateRunning:
		// Воркер мог уже прочитать список SMS устройства — без повторного захода
		// выданное после этого момента осталось бы недоставленным.
		q.state[deviceID] = stateRerun
	}
	q.mu.Unlock()
	q.nudge()
}

func (q *DeliveryQueue) nudge() {
	select {
	case q.wake <- struct{}{}:
	default: // буфер полон — будить больше некого, воркеры и так дойдут до очереди
	}
}

func (q *DeliveryQueue) loop() {
	defer q.wg.Done()
	for {
		select {
		case <-q.ctx.Done():
			return
		case <-q.wake:
		}
		for q.ctx.Err() == nil {
			deviceID, parent, ok := q.take()
			if !ok {
				break
			}
			q.nudge() // в очереди может быть ещё — будим соседа, пока сами заняты сокетом
			// Контекст отвязан от отмены: взятая заявка дорабатывается и при остановке.
			// Сигнал широковещательный, поэтому такой спан есть и на инстансах, у которых
			// сокета нет: у них он короткий и пустой.
			ctx, span := tracer.Start(
				trace.ContextWithSpanContext(context.WithoutCancel(q.ctx), parent),
				"delivery.device",
				trace.WithAttributes(attribute.String("device_id", deviceID.String())))
			q.deliver(ctx, deviceID)
			span.End()
			q.finish(deviceID)
		}
	}
}

func (q *DeliveryQueue) take() (uuid.UUID, trace.SpanContext, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.pending) == 0 {
		q.pending = nil // отпускаем массив, выросший на пике
		return uuid.Nil, trace.SpanContext{}, false
	}
	deviceID := q.pending[0]
	q.pending = q.pending[1:]
	q.state[deviceID] = stateRunning
	parent := q.parents[deviceID]
	delete(q.parents, deviceID)
	return deviceID, parent, true
}

func (q *DeliveryQueue) finish(deviceID uuid.UUID) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.state[deviceID] == stateRerun {
		q.state[deviceID] = stateQueued
		q.pending = append(q.pending, deviceID)
		return
	}
	delete(q.state, deviceID)
}

func (q *DeliveryQueue) Close(ctx context.Context) error {
	q.cancel()
	done := make(chan struct{})
	go func() {
		q.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
