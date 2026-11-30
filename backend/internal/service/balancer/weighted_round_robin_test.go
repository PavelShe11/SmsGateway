package balancer

import (
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
)

func TestNativeWeight_GivesWeightInARow(t *testing.T) {
	c := []*entity.Device{dev("A", 2, 10, 0), dev("B", 1, 10, 0), dev("C", 1, 10, 0)}
	b := &weightedRoundRobin{}

	if got := names(run(b, c, 5)); got != "AABCA" {
		t.Fatalf("вес отдаётся подряд: ожидалось AABCA, got %s", got)
	}
}

// Недобранный остаток веса выпавшего сгорает: Б получил 1 из 3 и пропал — вернувшись,
// получит свои 3 целиком, когда круг дойдёт, а не оставшиеся 2.
func TestNativeWeight_BurnsRemainderOfDroppedBookmark(t *testing.T) {
	gone := dev("B", 3, 10, 0)
	c := []*entity.Device{dev("A", 1, 10, 0), dev("C", 1, 10, 0)}
	b := &weightedRoundRobin{state: NativeWeight{
		Rotation: Rotation{LastDeviceID: &gone.ID},
		Count:    1,
	}}

	if got := b.Pick(c); got.Name != "C" {
		t.Fatalf("остаток веса выпавшего не удерживает ход, got %s", got.Name)
	}
}

func TestNativeWeight_PickWithoutRecordDoesNotAdvance(t *testing.T) {
	c := []*entity.Device{dev("A", 2, 10, 0), dev("B", 1, 10, 0)}
	b := &weightedRoundRobin{}

	if b.Pick(c).Name != b.Pick(c).Name {
		t.Fatal("без Record счётчик не растёт и закладка не двигается")
	}
}
