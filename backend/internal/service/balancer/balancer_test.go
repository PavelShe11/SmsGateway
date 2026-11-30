package balancer

import (
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
)

// dev — кандидат в том виде, в каком его отдаёт этап 2 (§7): уже онлайн, активен и со
// свободным местом. Порядок обхода задан ID (§4), и список приходит уже отсортированным
// по нему; чтобы тесты оставались читаемыми, id выводится из имени — для однобуквенных
// имён порядок по id совпадает с алфавитным, и «A, B, C» в литерале среза означает то
// же, что и в выборке.
func dev(name string, weight, capacity, queue int32) *entity.Device {
	return devWithID(name, uuid.UUID{0: name[0]}, weight, capacity, queue)
}

// devWithID — там, где имя и порядок надо развести намеренно: одинаковые имена, или
// якорь, который обязан сортироваться между кандидатами.
func devWithID(name string, id uuid.UUID, weight, capacity, queue int32) *entity.Device {
	return &entity.Device{
		ID: id, Name: name,
		BalancerWeight: weight, QueueCapacity: capacity, Queue: queue,
	}
}

func names(picks []*entity.Device) string {
	out := ""
	for _, d := range picks {
		out += d.Name
	}
	return out
}

// run — типовой сценарий: n SMS подряд, каждая выдача подтверждена (Record вызывается).
func run(b Balancer, candidates []*entity.Device, n int) []*entity.Device {
	var picks []*entity.Device
	for i := 0; i < n; i++ {
		picked := b.Pick(candidates)
		if picked == nil {
			break
		}
		b.Record(picked)
		picks = append(picks, picked)
	}
	return picks
}
