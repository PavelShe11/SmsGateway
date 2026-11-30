package balancer

import (
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
)

// Проценты, а не абсолютная нагрузка: у А ёмкость 40 и 10 занятых (четверть), у Б
// ёмкость 4 и 2 занятых (половина). Абсолютное сравнение видит «10 против 2» и отдало бы
// SMS телефону Б, у которого места почти не осталось.
func TestLeastLoaded_ComparesPercentNotAbsolute(t *testing.T) {
	a := dev("A", 1, 40, 10)
	bDev := dev("B", 1, 4, 2)
	b := &leastLoaded{}

	if got := b.Pick([]*entity.Device{a, bDev}); got != a {
		t.Fatalf("менее загруженным по проценту является A, got %s", got.Name)
	}
}

func TestPick_NilOnEmptyCandidates(t *testing.T) {
	for name, b := range map[string]Balancer{
		"random":       &random{},
		"least_loaded": &leastLoaded{},
		"round_robin":  &roundRobin{},
		"native":       &weightedRoundRobin{},
		"smooth":       &smoothWeightedRoundRobin{current: SmoothWeights{}},
	} {
		if got := b.Pick(nil); got != nil {
			t.Fatalf("%s: без кандидатов должен вернуться nil, got %v", name, got)
		}
	}
}

// Выбор берётся заново на каждую SMS — иначе вся пачка уехала бы одному телефону.
func TestRandom_SpreadsAcrossCandidates(t *testing.T) {
	c := []*entity.Device{dev("A", 1, 100, 0), dev("B", 1, 100, 0), dev("C", 1, 100, 0)}
	b := &random{}

	seen := map[string]bool{}
	for _, d := range run(b, c, 200) {
		seen[d.Name] = true
	}
	if len(seen) != 3 {
		t.Fatalf("за 200 выдач должны встретиться все три кандидата, got %v", seen)
	}
}
