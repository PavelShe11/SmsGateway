package service

import (
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
)

func dev(name string) *entity.Device {
	return &entity.Device{ID: uuid.New(), Name: name, QueueCapacity: 10, Queue: 0}
}

func TestEligibleFor_UnaddressedGoesToAnyone(t *testing.T) {
	c := []*entity.Device{dev("А"), dev("Б")}
	if got := eligibleFor(&PendingSms{Sms: &entity.Sms{}}, c); len(got) != 2 {
		t.Fatalf("ничья SMS подходит любому кандидату, got %d", len(got))
	}
}

func TestEligibleFor_AddressedGoesOnlyToItsDevice(t *testing.T) {
	c := []*entity.Device{dev("А"), dev("Б")}
	sms := &PendingSms{Sms: &entity.Sms{RequestedDeviceID: &c[1].ID}}

	got := eligibleFor(sms, c)
	if len(got) != 1 || got[0].ID != c[1].ID {
		t.Fatal("адресованная достаётся ровно своему телефону")
	}
}

// SMS по SIM едет туда, где SIM стоит СЕЙЧАС, — на этом и держится hold (§19).
func TestEligibleFor_SimFollowsWhereItIsNow(t *testing.T) {
	c := []*entity.Device{dev("А"), dev("Б")}
	simID := uuid.New()
	sms := &PendingSms{Sms: &entity.Sms{RequestedSimID: &simID}, SimDeviceID: &c[1].ID}

	got := eligibleFor(sms, c)
	if len(got) != 1 || got[0].ID != c[1].ID {
		t.Fatal("SMS по SIM едет в телефон, где эта SIM стоит сейчас")
	}
}

// Адресат перестал принадлежать аккаунту — SMS снова ничья (§19).
func TestEligibleFor_LostAddresseeBecomesFree(t *testing.T) {
	c := []*entity.Device{dev("А"), dev("Б")}
	gone := uuid.New()
	sms := &PendingSms{Sms: &entity.Sms{RequestedDeviceID: &gone}, DeviceLost: true}

	if got := eligibleFor(sms, c); len(got) != 2 {
		t.Fatalf("SMS отвязанного адресата доступна всем, got %d", len(got))
	}
}

// Телефон без свободного места в стратегию не попадает вовсе: гейт стоит ПЕРЕД ней.
func TestEligibleFor_FullDeviceExcluded(t *testing.T) {
	full := &entity.Device{ID: uuid.New(), Name: "А", QueueCapacity: 5, Queue: 5}
	if got := eligibleFor(&PendingSms{Sms: &entity.Sms{}}, []*entity.Device{full}); len(got) != 0 {
		t.Fatal("забитый телефон не должен доходить до стратегии")
	}
}

// Ёмкость понизили ниже нагрузки — отрицательное число мест читается как ноль (§2).
func TestEligibleFor_OverloadedDeviceExcluded(t *testing.T) {
	over := &entity.Device{ID: uuid.New(), Name: "А", QueueCapacity: 2, Queue: 7}
	if got := eligibleFor(&PendingSms{Sms: &entity.Sms{}}, []*entity.Device{over}); len(got) != 0 {
		t.Fatal("перегруженный телефон новых задач не получает")
	}
}
