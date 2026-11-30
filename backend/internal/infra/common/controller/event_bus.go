package controller

import (
	"sync"

	"github.com/google/uuid"
)

// eventBuffer — глубина буфера подписчика. Больше не нужно: события
// коалесцируются на стороне SSE-хендлера, и очередь глубже нескольких штук
// означала бы, что клиент всё равно уже не успевает.
const eventBuffer = 8

// Event — то, что уходит подписчику: вид события и непрозрачная для шины
// полезная нагрузка (JSON-строка либо пусто для событий без данных).
type Event struct {
	Kind string
	Data string
}

// EventBus — разветвитель уведомлений панели: один источник (NOTIFY-слушатель)
// и сколько угодно SSE-соединений на пользователя. Тонкий транспорт, как и Ws:
// не знает ни какие виды событий через него идут, ни что с ними делает получатель.
type EventBus struct {
	mu     sync.RWMutex
	subs   map[uuid.UUID]map[uint64]chan Event
	nextID uint64
}

func NewEventBus() *EventBus {
	return &EventBus{subs: make(map[uuid.UUID]map[uint64]chan Event)}
}

// Subscribe возвращает канал событий и функцию отписки. Отписка идемпотентна:
// хендлер зовёт её через defer, и повторный вызов не должен ломать чужую подписку,
// занявшую тот же номер.
func (b *EventBus) Subscribe(userID uuid.UUID) (<-chan Event, func()) {
	b.mu.Lock()
	b.nextID++
	id := b.nextID
	ch := make(chan Event, eventBuffer)
	if b.subs[userID] == nil {
		b.subs[userID] = make(map[uint64]chan Event)
	}
	b.subs[userID][id] = ch
	b.mu.Unlock()

	var once sync.Once
	cancel := func() {
		once.Do(func() {
			b.mu.Lock()
			defer b.mu.Unlock()
			delete(b.subs[userID], id)
			// Пустую внутреннюю мапу убираем: иначе по записи остаётся навсегда
			// на каждого пользователя, который хоть раз открывал панель.
			if len(b.subs[userID]) == 0 {
				delete(b.subs, userID)
			}
		})
	}
	return ch, cancel
}

// Publish рассылает событие всем подписчикам пользователя.
//
// WHY неблокирующе: при синхронной записи один зависший SSE-клиент остановил бы
// доставку всем остальным — Publish вызывается из обработчика NOTIFY, и тот встал
// бы целиком. Потеря при переполнении безопасна: событие означает «что-то
// изменилось» и идемпотентно, следующее всё равно приведёт к перечитыванию.
func (b *EventBus) Publish(userID uuid.UUID, kind, data string) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	for _, ch := range b.subs[userID] {
		select {
		case ch <- Event{Kind: kind, Data: data}:
		default:
		}
	}
}
