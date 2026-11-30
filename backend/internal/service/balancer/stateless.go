package balancer

import (
	"math/rand/v2"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
)

// stateless — общая половина random и least_loaded: состояния у них нет, помнить между
// вызовами нечего, и Record'у делать буквально нечего (§4). Сохранять им тоже нечего —
// фабрика отдаёт им noSave.
type stateless struct{}

func (stateless) Record(*entity.Device) {}

type random struct{ stateless }

func (random) Pick(candidates []*entity.Device) *entity.Device {
	if len(candidates) == 0 {
		return nil
	}
	// Выбор берётся заново на каждую SMS — иначе вся пачка уехала бы одному телефону (§7).
	return candidates[rand.IntN(len(candidates))]
}

type leastLoaded struct{ stateless }

// Сравниваются ПРОЦЕНТЫ, а не абсолютная нагрузка: ёмкость у каждого телефона своя (§2).
// У А ёмкость 40 и 10 занятых — четверть, готов принять ещё тридцать; у Б ёмкость 4 и 2
// занятых — половина, примет ещё два. Абсолютное сравнение видит «10 против 2» и отдаёт
// SMS телефону Б, у которого места почти не осталось.
func (leastLoaded) Pick(candidates []*entity.Device) *entity.Device {
	if len(candidates) == 0 {
		return nil
	}
	best := 0
	for i := 1; i < len(candidates); i++ {
		if loadPct(candidates[i]) < loadPct(candidates[best]) {
			best = i
		}
	}
	return candidates[best]
}

// Знаменатель положителен всегда: нулевая ёмкость запрещена CHECK'ом (§2), особого
// случая не требуется.
func loadPct(d *entity.Device) float64 {
	return float64(d.Queue) / float64(d.QueueCapacity)
}
