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

// Указаны и устройство, и SIM (так шлёт панель, выбрав телефон и слот): пока оба
// ограничения выполнимы, подходит только их пересечение.
func TestEligibleFor_DeviceAndSimIntersect(t *testing.T) {
	c := []*entity.Device{dev("А"), dev("Б")}
	simID := uuid.New()
	sms := &PendingSms{
		Sms:         &entity.Sms{RequestedDeviceID: &c[1].ID, RequestedSimID: &simID},
		SimDeviceID: &c[1].ID,
	}

	got := eligibleFor(sms, c)
	if len(got) != 1 || got[0].ID != c[1].ID {
		t.Fatal("устройство и SIM совпали — подходит ровно этот телефон")
	}
}

// SIM переехала, а устройство никто не отвязывал: выбор пользователя держит SMS за
// телефоном — она ждёт возврата SIM, а не уезжает следом за ней. Иначе предикат разошёлся
// бы с ClaimSmsForDevice (§8) и SMS молча пропускалась бы каждым проходом.
func TestEligibleFor_SimMovedButDeviceStillOursWaits(t *testing.T) {
	c := []*entity.Device{dev("А"), dev("Б")}
	simID := uuid.New()
	sms := &PendingSms{
		Sms:         &entity.Sms{RequestedDeviceID: &c[1].ID, RequestedSimID: &simID},
		SimDeviceID: &c[0].ID, // SIM переставили в А
	}

	if got := eligibleFor(sms, c); len(got) != 0 {
		t.Fatalf("SMS ждёт свой телефон, а не едет за SIM, got %d", len(got))
	}
}

// Отвязали телефон — единственный сценарий смены получателя (§19): устройство отпало,
// удерживает только SIM, и SMS уезжает туда, где SIM стоит сейчас (hold).
func TestEligibleFor_LostDeviceLetsSimTakeOver(t *testing.T) {
	c := []*entity.Device{dev("А"), dev("Б")}
	gone, simID := uuid.New(), uuid.New()
	sms := &PendingSms{
		Sms:         &entity.Sms{RequestedDeviceID: &gone, RequestedSimID: &simID},
		DeviceLost:  true,
		SimDeviceID: &c[0].ID,
	}

	got := eligibleFor(sms, c)
	if len(got) != 1 || got[0].ID != c[0].ID {
		t.Fatal("после отвязки SMS удерживает SIM, а не отвязанное устройство")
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

// addressee — «чья это SMS». Отвечать должен он, а не позиция в срезе кандидатов:
// eligible[0] давал бы сегодня тот же телефон только потому, что eligibleFor успела сузить
// список до одного, — допущение, живущее в другой функции.
func TestAddressee_DeviceWinsOverSim(t *testing.T) {
	devID, simID, elsewhere := uuid.New(), uuid.New(), uuid.New()
	sms := &PendingSms{
		Sms:         &entity.Sms{RequestedDeviceID: &devID, RequestedSimID: &simID},
		SimDeviceID: &elsewhere,
	}

	if got := addressee(sms); got == nil || *got != devID {
		t.Fatal("пока телефон наш, получатель он — где бы ни оказалась SIM")
	}
}

// Отвязка — единственное, что снимает телефон с должности получателя (§19).
func TestAddressee_LostDeviceHandsOverToSim(t *testing.T) {
	gone, simID, holder := uuid.New(), uuid.New(), uuid.New()
	sms := &PendingSms{
		Sms:         &entity.Sms{RequestedDeviceID: &gone, RequestedSimID: &simID},
		DeviceLost:  true,
		SimDeviceID: &holder,
	}

	if got := addressee(sms); got == nil || *got != holder {
		t.Fatal("после отвязки получателя определяет SIM")
	}
}

// SIM не стоит сейчас ни в одном устройстве: SMS адресована, но отдавать её некому.
// Важно, что это nil, а не «кто-нибудь» — иначе SMS ушла бы с чужого номера.
func TestAddressee_SimNowhereIsNil(t *testing.T) {
	simID := uuid.New()
	sms := &PendingSms{Sms: &entity.Sms{RequestedSimID: &simID}}

	if got := addressee(sms); got != nil {
		t.Fatal("SIM ни в одном устройстве — получателя нет, а не первый попавшийся")
	}
}

func TestAddressee_UnaddressedIsNil(t *testing.T) {
	if got := addressee(&PendingSms{Sms: &entity.Sms{}}); got != nil {
		t.Fatal("у ничьей SMS получателя нет — её место занимает балансировщик")
	}
}

// addressed — тот же критерий, что различает ветки eligibleFor: балансировщика касаются
// только ничьи SMS (§4), поэтому assign должен опознавать адресованные тем же правилом.
func TestAddressed_UnaddressedIsFalse(t *testing.T) {
	if addressed(&PendingSms{Sms: &entity.Sms{}}) {
		t.Fatal("ничья SMS не адресована")
	}
}

func TestAddressed_ByDeviceIsTrue(t *testing.T) {
	id := uuid.New()
	if !addressed(&PendingSms{Sms: &entity.Sms{RequestedDeviceID: &id}}) {
		t.Fatal("SMS с requested_device_id и живым адресатом — адресована")
	}
}

func TestAddressed_BySimIsTrue(t *testing.T) {
	id := uuid.New()
	if !addressed(&PendingSms{Sms: &entity.Sms{RequestedSimID: &id}}) {
		t.Fatal("SMS с requested_sim_id и живым адресатом — адресована")
	}
}

// Адресат потерян (устройство/SIM больше не наши, §19) — SMS снова ничья и должна
// пройти через балансировщик наравне с остальными.
func TestAddressed_LostDeviceIsFalse(t *testing.T) {
	id := uuid.New()
	if addressed(&PendingSms{Sms: &entity.Sms{RequestedDeviceID: &id}, DeviceLost: true}) {
		t.Fatal("потерянный адресат по устройству делает SMS снова ничьей")
	}
}

func TestAddressed_LostSimIsFalse(t *testing.T) {
	id := uuid.New()
	if addressed(&PendingSms{Sms: &entity.Sms{RequestedSimID: &id}, SimLost: true}) {
		t.Fatal("потерянный адресат по SIM делает SMS снова ничьей")
	}
}
