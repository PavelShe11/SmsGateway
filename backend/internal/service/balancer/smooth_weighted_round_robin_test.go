package balancer

import (
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
)

// Веса 5/1/1: нативный дал бы AAAAABC, smooth раскладывает те же доли вперемешку.
func TestSmooth_MatchesNginxSequence(t *testing.T) {
	c := []*entity.Device{dev("A", 5, 100, 0), dev("B", 1, 100, 0), dev("C", 1, 100, 0)}
	b := &smoothWeightedRoundRobin{current: SmoothWeights{}}

	if got := names(run(b, c, 7)); got != "AABACAA" {
		t.Fatalf("ожидалась последовательность nginx AABACAA, got %s", got)
	}
}

// После полного круга состояние возвращается в нули — свойство алгоритма, и заодно
// защита от накопления, которое исказило бы следующий круг.
func TestSmooth_ReturnsToZeroAfterFullCycle(t *testing.T) {
	c := []*entity.Device{dev("A", 5, 100, 0), dev("B", 1, 100, 0), dev("C", 1, 100, 0)}
	b := &smoothWeightedRoundRobin{current: SmoothWeights{}}

	run(b, c, 7)
	for id, w := range b.current {
		if w != 0 {
			t.Fatalf("после полного круга веса должны обнулиться, у %s осталось %d", id, w)
		}
	}
}

// Доли за круг совпадают с весами — то же соотношение, что у нативного варианта.
func TestSmooth_SharesMatchWeights(t *testing.T) {
	c := []*entity.Device{dev("A", 5, 100, 0), dev("B", 1, 100, 0), dev("C", 1, 100, 0)}
	b := &smoothWeightedRoundRobin{current: SmoothWeights{}}

	counts := map[string]int{}
	for _, d := range run(b, c, 70) {
		counts[d.Name]++
	}
	if counts["A"] != 50 || counts["B"] != 10 || counts["C"] != 10 {
		t.Fatalf("доли должны совпасть с весами 5/1/1, got %v", counts)
	}
}

// Черновик: Pick без Record не трогает состояние. Тот же инвариант, что у ротации,
// но здесь он неочевиден — алгоритм по построению пишет на каждом выборе.
func TestSmooth_PickWithoutRecordDoesNotMutate(t *testing.T) {
	c := []*entity.Device{dev("A", 5, 100, 0), dev("B", 1, 100, 0)}
	b := &smoothWeightedRoundRobin{current: SmoothWeights{}}

	b.Pick(c)
	b.Pick(c)
	if len(b.current) != 0 {
		t.Fatalf("Pick не должен менять current до Record, got %v", b.current)
	}
}

// Вес выпавшего замораживается: он не растёт и не тратится, пока устройство вне
// кандидатов, и продолжается с того же числа при возвращении.
func TestSmooth_FrozenWeightSurvivesOffline(t *testing.T) {
	offline := dev("B", 1, 100, 0)
	c := []*entity.Device{dev("A", 5, 100, 0)}
	b := &smoothWeightedRoundRobin{current: SmoothWeights{offline.ID: 3}}

	run(b, c, 4)
	if got := b.current[offline.ID]; got != 3 {
		t.Fatalf("вес выпавшего должен остаться 3, got %d", got)
	}
}

// Сумма считается по кандидатам прохода, а не по всему парку: иначе при части парка
// офлайн прибавляли бы больше, чем вычитаем, и current_weight рос бы без границы.
func TestSmooth_TotalCountsCandidatesOnly(t *testing.T) {
	c := []*entity.Device{dev("A", 5, 100, 0), dev("B", 1, 100, 0)}
	b := &smoothWeightedRoundRobin{current: SmoothWeights{}}

	run(b, c, 60)
	for id, w := range b.current {
		if w > 6 || w < -6 {
			t.Fatalf("current_weight ограничен суммой весов кандидатов (6), у %s стало %d", id, w)
		}
	}
}
