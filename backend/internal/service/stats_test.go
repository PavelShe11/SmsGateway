package service

import (
	"slices"
	"strings"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
)

// Больше очередь — выше; при равной очереди онлайн с меньшим зарядом выше, офлайн в конце.
// Офлайн по заряду не сравниваются (E с 1% остаётся перед F с 99%): равные сохраняют
// исходный порядок, и строки не прыгают между запросами.
func TestDashboardOrder(t *testing.T) {
	dev := func(name string, queue int32, online bool, battery int32) *entity.Device {
		return &entity.Device{Name: name, Queue: queue, IsOnline: online, Battery: battery}
	}
	devices := []*entity.Device{
		dev("D", 0, true, 10),
		dev("C", 5, false, 5),
		dev("A", 5, true, 80),
		dev("E", 0, false, 1),
		dev("B", 5, true, 20),
		dev("F", 0, false, 99),
	}

	slices.SortStableFunc(devices, dashboardOrder)

	names := make([]string, 0, len(devices))
	for _, d := range devices {
		names = append(names, d.Name)
	}
	if got, want := strings.Join(names, " "), "B A C D E F"; got != want {
		t.Fatalf("dashboard order = %s, want %s", got, want)
	}
}
