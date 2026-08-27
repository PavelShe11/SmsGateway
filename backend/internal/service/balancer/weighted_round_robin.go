package balancer

import "github.com/PavelShe11/SmsGateway/backend/internal/entity"

// weightedRoundRobin — нативный WRR: устройство получает balancer_weight SMS ПОДРЯД,
// потом ход переходит следующему по id. При весах 5/1/1 это А А А А А Б В.
// Ровный вариант — в smooth_weighted_round_robin.go, это отдельная стратегия, а не
// режим этой: смешивать реализации незачем, у них разное состояние.
type weightedRoundRobin struct{ state NativeWeight }

// Если тот, на кого указывает закладка, в этом проходе не кандидат (ушёл офлайн, снят с
// активности), недобранный остаток его веса сгорает: выпавшее устройство отфильтровано
// так, как будто его нет. Вернётся — получит свой вес целиком, когда круг до него дойдёт.
func (w *weightedRoundRobin) Pick(candidates []*entity.Device) *entity.Device {
	if len(candidates) == 0 {
		return nil
	}
	if last := byID(candidates, w.state.LastDeviceID); last != nil && w.state.Count < last.BalancerWeight {
		return last
	}
	return nextByID(candidates, w.state.LastDeviceID)
}

func (w *weightedRoundRobin) Record(picked *entity.Device) {
	if w.state.LastDeviceID != nil && *w.state.LastDeviceID == picked.ID {
		w.state.Count++
		return
	}
	w.state = NativeWeight{
		Rotation: Rotation{LastDeviceID: &picked.ID},
		Count:    1,
	}
}
