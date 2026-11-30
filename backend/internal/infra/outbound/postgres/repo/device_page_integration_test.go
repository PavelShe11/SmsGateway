package repo

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
)

// seedDevice заводит устройство аккаунта. age — сколько минут назад оно добавлено: в одной
// транзакции now() у всех строк одинаковый, а порядок «новые выше» нужен явный.
func seedDevice(t *testing.T, tx *sql.Tx, userID uuid.UUID, name string, online, active bool, battery, age int) uuid.UUID {
	t.Helper()
	id := insertDevice(t, tx, &userID)
	if _, err := tx.Exec(`UPDATE device_settings SET name = $2, is_active = $3 WHERE device_id = $1`, id, name, active); err != nil {
		t.Fatalf("update settings: %v", err)
	}
	// is_online производен от online_conn_id (CHECK devices_online_consistent).
	if _, err := tx.Exec(
		`UPDATE devices SET is_online = $2, online_conn_id = CASE WHEN $2 THEN gen_random_uuid() END,
		 battery = $3, created_at = now() - make_interval(mins => $4) WHERE id = $1`,
		id, online, battery, age,
	); err != nil {
		t.Fatalf("update device: %v", err)
	}
	return id
}

func deviceNames(ds []*entity.Device) string {
	names := make([]string, len(ds))
	for i, d := range ds {
		names[i] = d.Name
	}
	return strings.Join(names, " ")
}

// Страница: online сверху, внутри новые выше; вкладка и поиск режут выборку, чужие устройства
// не видны; % в поиске — буква, а не шаблон. Счётчики вкладок — с поиском, но без вкладки.
func TestDeviceRepo_FindPageAndCounts(t *testing.T) {
	_, tx := newTestTx(t)
	r := NewDeviceRepo(tx)
	ctx := context.Background()
	userID := insertUser(t, tx)
	seedDevice(t, tx, userID, "Alpha", false, true, 50, 30)
	seedDevice(t, tx, userID, "Beta", true, true, 50, 20)
	seedDevice(t, tx, userID, "Gamma", true, false, 50, 10)
	seedDevice(t, tx, userID, "alpha-2", false, false, 50, 5)
	otherUser := insertUser(t, tx)
	seedDevice(t, tx, otherUser, "Alpha-foreign", true, true, 50, 1)

	pages := []struct {
		name, status, search string
		limit, offset        int32
		want                 string
	}{
		{"все", "all", "", 10, 0, "Gamma Beta alpha-2 Alpha"},
		{"вторая страница", "all", "", 2, 2, "alpha-2 Alpha"},
		{"неактивные", "inactive", "", 10, 0, "Gamma alpha-2"},
		{"поиск без регистра", "all", "ALPHA", 10, 0, "alpha-2 Alpha"},
		{"процент — не шаблон", "all", "%", 10, 0, ""},
	}
	for _, p := range pages {
		got, err := r.FindPage(ctx, userID, p.status, p.search, p.limit, p.offset)
		if err != nil {
			t.Fatalf("%s: find page: %v", p.name, err)
		}
		if names := deviceNames(got); names != p.want {
			t.Fatalf("%s: got %q, want %q", p.name, names, p.want)
		}
	}

	counts, err := r.CountByStatus(ctx, userID, "")
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	if want := (entity.DeviceCounts{All: 4, Online: 2, Offline: 2, Active: 2, Inactive: 2}); counts != want {
		t.Fatalf("counts = %+v, want %+v", counts, want)
	}
	counts, err = r.CountByStatus(ctx, userID, "alpha")
	if err != nil {
		t.Fatalf("count with search: %v", err)
	}
	if want := (entity.DeviceCounts{All: 2, Online: 0, Offline: 2, Active: 1, Inactive: 1}); counts != want {
		t.Fatalf("counts with search = %+v, want %+v", counts, want)
	}
}

// Порядок дашборда — тот же, что был у dashboardOrder: больше очередь — выше; при равной
// очереди online выше, среди online меньше заряд — выше; offline по заряду не сравниваются —
// новые выше. limit отрезает начало этого порядка.
func TestDeviceRepo_FindForDashboard_Order(t *testing.T) {
	_, tx := newTestTx(t)
	r := NewDeviceRepo(tx)
	ctx := context.Background()
	userID := insertUser(t, tx)
	queue := func(id uuid.UUID, n int) {
		for i := 0; i < n; i++ {
			assignSms(t, tx, userID, id, "pending")
		}
	}

	seedDevice(t, tx, userID, "D", true, true, 10, 60)
	queue(seedDevice(t, tx, userID, "C", false, true, 5, 50), 5)
	queue(seedDevice(t, tx, userID, "A", true, true, 80, 40), 5)
	queue(seedDevice(t, tx, userID, "B", true, true, 20, 30), 5)
	seedDevice(t, tx, userID, "F", false, true, 99, 25)
	seedDevice(t, tx, userID, "E", false, true, 1, 20) // новее F

	all, err := r.FindForDashboard(ctx, userID, 10)
	if err != nil {
		t.Fatalf("find for dashboard: %v", err)
	}
	if got := deviceNames(all); got != "B A C D E F" {
		t.Fatalf("dashboard order = %q, want %q", got, "B A C D E F")
	}
	top, err := r.FindForDashboard(ctx, userID, 3)
	if err != nil {
		t.Fatalf("find for dashboard, limit 3: %v", err)
	}
	if got := deviceNames(top); got != "B A C" {
		t.Fatalf("top 3 = %q, want %q", got, "B A C")
	}
}
