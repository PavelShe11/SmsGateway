package balancer

import (
	"bytes"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
)

type roundRobin struct{ state Rotation }

func (r *roundRobin) Pick(candidates []*entity.Device) *entity.Device {
	return nextByID(candidates, r.state.LastDeviceID)
}

func (r *roundRobin) Record(picked *entity.Device) {
	r.state = Rotation{LastDeviceID: &picked.ID}
}

// nextByID — первый кандидат, чей id строго после id последнего фактического получателя,
// с заворотом по кругу. Кандидаты приходят уже упорядоченными по id — так их отдаёт
// выборка этапа 2 (§7), сортировать здесь нечего.
//
// Якорь — id, а не позиция в списке: выпавшие кандидаты в список не попадают вовсе, и их
// уход не должен сбрасывать круг в начало. Поэтому сравнивается значение ключа, а искать
// якорь в списке не требуется.
//
// bytes.Compare, а не сравнение строк: uuid.UUID — это [16]byte, и Postgres сравнивает
// uuid тем же memcmp, поэтому порядок здесь совпадает с ORDER BY выборки. nil-якорь
// (состояния нет) даёт первого по порядку.
func nextByID(candidates []*entity.Device, after *uuid.UUID) *entity.Device {
	if len(candidates) == 0 {
		return nil
	}
	if after != nil {
		for i := range candidates {
			if bytes.Compare(candidates[i].ID[:], after[:]) > 0 {
				return candidates[i]
			}
		}
	}
	return candidates[0]
}

func byID(candidates []*entity.Device, id *uuid.UUID) *entity.Device {
	if id == nil {
		return nil
	}
	for i := range candidates {
		if candidates[i].ID == *id {
			return candidates[i]
		}
	}
	return nil
}
