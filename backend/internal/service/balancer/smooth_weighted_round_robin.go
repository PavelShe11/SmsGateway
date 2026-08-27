package balancer

import "github.com/PavelShe11/SmsGateway/backend/internal/entity"

// smoothWeightedRoundRobin — алгоритм nginx (ngx_http_upstream_get_peer):
//
//	всем current_weight += weight
//	победитель = max(current_weight)
//	победителю current_weight -= сумма весов
//
// Даёт то же соотношение долей, что и нативный WRR, но вперемешку: 5/1/1 → А А Б А В А А
// вместо А А А А А Б В. После полного круга состояние возвращается в нули.
type smoothWeightedRoundRobin struct {
	current SmoothWeights
	// pending — результат последнего Pick. Применяется только в Record: Pick может не
	// дойти до фиксации выдачи (CAS проиграл), и тогда ход не засчитывается, как и
	// закладка round_robin не двигается, если SMS не взял никто (§4).
	pending SmoothWeights
}

func (s *smoothWeightedRoundRobin) Pick(candidates []*entity.Device) *entity.Device {
	if len(candidates) == 0 {
		return nil
	}

	next := make(SmoothWeights, len(candidates))
	var total int32
	best := -1
	for i := range candidates {
		// total — сумма по КАНДИДАТАМ этого прохода, а не по всему парку: так доли сами
		// ренормализуются между оставшимися, а current_weight не растёт без границы,
		// когда часть парка офлайн (иначе прибавляли бы больше, чем вычитаем).
		total += candidates[i].BalancerWeight
		next[candidates[i].ID] = s.current[candidates[i].ID] + candidates[i].BalancerWeight
		if best < 0 || next[candidates[i].ID] > next[candidates[best].ID] {
			best = i
		}
	}
	next[candidates[best].ID] -= total

	s.pending = next
	return candidates[best]
}

// Record применяет черновик. Устройства, которых среди кандидатов не было, в черновик не
// попали — их current_weight замораживается и переживает офлайн нетронутым. Значение
// ограничено суммой весов, поэтому вернувшееся устройство не берёт берст.
func (s *smoothWeightedRoundRobin) Record(*entity.Device) {
	for id, w := range s.pending {
		s.current[id] = w
	}
	s.pending = nil
}
