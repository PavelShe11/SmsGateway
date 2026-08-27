// Package balancer отвечает ровно на один вопрос: какому телефону достанется ничья SMS
// (§4 docs/sms-dispatch-design.md). Зависимостей у пакета нет намеренно — ни репозитория,
// ни context: гейт свободных мест (§2), FIFO-выборка и фиксация выдачи живут в проходе
// сервиса, иначе их пришлось бы повторить в каждой из пяти реализаций, и при random или
// round_robin ёмкость не сработала бы вообще.
package balancer

import (
	"context"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
)

const (
	Random                   = "random"
	LeastLoaded              = "least_loaded"
	RoundRobin               = "round_robin"
	WeightedRoundRobin       = "weighted_round_robin"        // нативный: вес подряд
	SmoothWeightedRoundRobin = "smooth_weighted_round_robin" // алгоритм nginx
)

// Кандидат — это *entity.Device, а не собственный узкий тип. Специально: набор
// оснований для решения у каждой стратегии свой (random смотрит только на id,
// least_loaded — на загрузку, round_robin — на id, взвешенные — на вес), и любой
// «минимально достаточный» тип пришлось бы расширять под каждую новую стратегию.
// Устройство и так описано целиком, а Battery/IsCharging/AgentVersion — вполне
// правдоподобные основания для будущих стратегий, доступные сразу.
//
// Список приходит уже отфильтрованным: только онлайн, только активные, только со
// свободным местом. Гейт (§2) стоит ПЕРЕД стратегией, и её дело — выбрать одного из
// годных, а не проверять годность (§4). Свободные места считаются как
// QueueCapacity − Queue; сам Queue проход двигает по ходу раскладки (§7), поэтому
// эти структуры — копии прохода, а не свежее чтение из БД.
//
// Rotation — состояние round_robin: id последнего фактического получателя. Он же и ключ
// сравнения — порядок обхода задан id (§4), и выпавшие кандидаты в список прохода не
// попадают, поэтому позиция ищется сравнением ключа, а не поиском по списку. nil означает
// «круг ещё не начинался»: либо состояния не было, либо устройство удалили физически и FK
// обнулил ссылку.
type Rotation struct {
	LastDeviceID *uuid.UUID
}

// NativeWeight — состояние нативного weighted_round_robin: та же закладка плюс сколько
// SMS подряд текущий получатель уже взял.
type NativeWeight struct {
	Rotation
	Count int32
}

// SmoothWeights — состояние smooth_weighted_round_robin: current_weight на устройство.
type SmoothWeights map[uuid.UUID]int32

// StateStore — хранилище состояний: пара методов на каждую стратегию, у которой оно есть.
// Ветвлений внутри нет и быть не может — каждый метод соответствует ровно одной таблице.
type StateStore interface {
	LoadRotation(ctx context.Context, userID uuid.UUID) (Rotation, error)
	SaveRotation(ctx context.Context, userID uuid.UUID, st Rotation) error
	LoadNativeWeight(ctx context.Context, userID uuid.UUID) (NativeWeight, error)
	SaveNativeWeight(ctx context.Context, userID uuid.UUID, st NativeWeight) error
	LoadSmoothWeights(ctx context.Context, userID uuid.UUID) (SmoothWeights, error)
	SaveSmoothWeights(ctx context.Context, userID uuid.UUID, st SmoothWeights) error
}

type Balancer interface {
	// Pick возвращает nil, если кандидатов нет. Состояние НЕ меняет: проход может не
	// дойти до фиксации выдачи, и тогда ход не засчитывается.
	Pick(candidates []*entity.Device) *entity.Device
	// Record засчитывает ход. Вызывается ТОЛЬКО после успешной фиксации выдачи:
	// состояние хранит фактического получателя, а не того, до кого дошла очередь (§4).
	Record(picked *entity.Device)
}

// Save — сохранение накопленного за проход. Функция, а не метод Balancer, и это главное
// решение здесь: состояние остаётся приватным полем своей реализации, наружу не выходит
// вовсе, и сами стратегии остаются без зависимостей — ни ctx, ни хранилища в их
// сигнатурах. Pick и Record проверяются юнит-тестами без единого фейка.
type Save func(ctx context.Context) error

func noSave(context.Context) error { return nil }

// Load — ЕДИНСТВЕННОЕ во всём механизме ветвление по имени стратегии. Дальше всё
// полиморфно: проход зовёт Pick/Record через интерфейс и save как функцию, не зная ни
// какая стратегия выбрана, ни в какой таблице лежит её состояние. Загрузка и сохранение
// сведены здесь же, поэтому «добавить стратегию» — это одна ветка, а не три места,
// которые надо держать в согласии.
//
// Load, а не New: функция ходит в БД и может вернуть ошибку. Конструктор с таким
// поведением сбивал бы с толку — имя должно называть то, что происходит.
//
// Неизвестное имя падает в дефолтный least_loaded, а не в ошибку: CHECK в миграции
// посторонних значений не пустит, а превращать проход в неудачу из-за настройки нельзя.
func Load(ctx context.Context, strategy string, store StateStore, userID uuid.UUID) (Balancer, Save, error) {
	switch strategy {
	case Random:
		return &random{}, noSave, nil

	case RoundRobin:
		st, err := store.LoadRotation(ctx, userID)
		if err != nil {
			return nil, nil, err
		}
		b := &roundRobin{state: st}
		return b, func(ctx context.Context) error {
			return store.SaveRotation(ctx, userID, b.state)
		}, nil

	case WeightedRoundRobin:
		st, err := store.LoadNativeWeight(ctx, userID)
		if err != nil {
			return nil, nil, err
		}
		b := &weightedRoundRobin{state: st}
		return b, func(ctx context.Context) error {
			return store.SaveNativeWeight(ctx, userID, b.state)
		}, nil

	case SmoothWeightedRoundRobin:
		st, err := store.LoadSmoothWeights(ctx, userID)
		if err != nil {
			return nil, nil, err
		}
		if st == nil {
			// Нулевая map читается как пустая, но пишется паникой, а Record кладёт в неё
			// черновик — единственное место, где состояние надо доинициализировать.
			st = SmoothWeights{}
		}
		b := &smoothWeightedRoundRobin{current: st}
		return b, func(ctx context.Context) error {
			return store.SaveSmoothWeights(ctx, userID, b.current)
		}, nil

	default:
		return &leastLoaded{}, noSave, nil
	}
}
