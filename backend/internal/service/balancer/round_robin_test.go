package balancer

import (
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
)

func TestRoundRobin_CyclesInIDOrder(t *testing.T) {
	c := []*entity.Device{dev("A", 1, 10, 0), dev("B", 1, 10, 0), dev("C", 1, 10, 0)}
	b := &roundRobin{}

	if got := names(run(b, c, 5)); got != "ABCAB" {
		t.Fatalf("ожидался обход по кругу ABCAB, got %s", got)
	}
}

// Пустая закладка — не «начать с произвольного», а «начать с первого по порядку»:
// nil-якорь означает, что круг ещё не начинался.
func TestRoundRobin_EmptyBookmarkStartsFirst(t *testing.T) {
	c := []*entity.Device{dev("A", 1, 10, 0), dev("B", 1, 10, 0)}
	b := &roundRobin{}

	if got := b.Pick(c); got.Name != "A" {
		t.Fatalf("без закладки круг начинается с первого кандидата, got %s", got.Name)
	}
}

// Главный тест решения про выпавших кандидатов: Б ушёл офлайн и в списке его нет,
// но круг обязан продолжиться с первого ПОСЛЕ него, а не сброситься на А.
func TestRoundRobin_ResumesAfterDroppedBookmark(t *testing.T) {
	gone := dev("B", 1, 10, 0)
	c := []*entity.Device{dev("A", 1, 10, 0), dev("C", 1, 10, 0)}
	b := &roundRobin{state: Rotation{LastDeviceID: &gone.ID}}

	if got := b.Pick(c); got.Name != "C" {
		t.Fatalf("после выпавшего Б круг продолжается с C, got %s", got.Name)
	}
}

// Заворот: закладка на последнем по порядку.
func TestRoundRobin_WrapsAround(t *testing.T) {
	c := []*entity.Device{dev("A", 1, 10, 0), dev("C", 1, 10, 0)}
	b := &roundRobin{state: Rotation{LastDeviceID: &c[1].ID}}

	if got := b.Pick(c); got.Name != "A" {
		t.Fatalf("после последнего кандидата круг заворачивается на первого, got %s", got.Name)
	}
}

// Ход засчитывается только Record'ом: Pick без подтверждения состояние не двигает,
// иначе отказавшая фиксация выдачи сдвигала бы круг на телефон, ничего не получивший.
func TestRoundRobin_PickWithoutRecordDoesNotAdvance(t *testing.T) {
	c := []*entity.Device{dev("A", 1, 10, 0), dev("B", 1, 10, 0)}
	b := &roundRobin{}

	first := b.Pick(c)
	second := b.Pick(c)
	if first.Name != second.Name {
		t.Fatalf("без Record закладка не двигается: %s != %s", first.Name, second.Name)
	}
}

// Закладка хранит ФАКТИЧЕСКОГО получателя: дошло до A, но взял B — записывается B,
// и следующий ход у того, кто за B.
func TestRoundRobin_BookmarkHoldsActualRecipient(t *testing.T) {
	c := []*entity.Device{dev("A", 1, 10, 0), dev("B", 1, 10, 0), dev("C", 1, 10, 0)}
	b := &roundRobin{}

	b.Record(c[1]) // выдачу получил B, хотя очередь дошла до A
	if got := b.Pick(c); got.Name != "C" {
		t.Fatalf("следующий ход за B, got %s", got.Name)
	}
}

// Имя в devices ничем не ограничено — уникального индекса на (user_id, name) нет, и имя
// свободно редактируется. Круг обязан обойти обоих одноимённых: якорем служит id (PK),
// иначе второй "Phone" не получил бы ни одной SMS никогда.
func TestRoundRobin_CyclesThroughSameNamedDevices(t *testing.T) {
	first := devWithID("Phone", uuid.UUID{0: 1}, 1, 10, 0)
	second := devWithID("Phone", uuid.UUID{0: 2}, 1, 10, 0)
	c := []*entity.Device{first, second}
	b := &roundRobin{}

	picks := run(b, c, 4)
	want := []*entity.Device{first, second, first, second}
	for i := range want {
		if picks[i] != want[i] {
			t.Fatalf("ход %d: одноимённые устройства обходятся по кругу по id, got %p", i, picks[i])
		}
	}
}
