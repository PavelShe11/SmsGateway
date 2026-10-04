package service

import (
	"context"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/service/balancer"
)

// Уже выданные, но не отданные телефону SMS (handed_at пуст) заново разложить ничего не
// стоит: своё место они уже занимают, и возврат+захват места в проходе сходятся в ноль.
// Но LIMIT очереди считается в НОВЫХ местах (free = ёмкость − занято), а такие строки
// съедают его бюджет наравне с невыданными — поэтому за проход их переразлагается только
// free штук. Отсюда «прогрессия»: телефон получает недосланное порциями по мере
// освобождения места, хотя места ему не нужны вовсе.
func TestRunPass_RevisableSmsDoesNotEatFreeSlotBudget(t *testing.T) {
	store := newFakeStore(devicesWithCapacity(map[string]int32{"А": 30}), nil, balancer.LeastLoaded)
	for i := 0; i < 20; i++ {
		store.addRevisableSms("А")
	}
	store.deviceByName("А").queue = 20 // те же 20 SMS занимают места (§2)
	svc := newTestSmsService(store)

	svc.DispatchForUser(context.Background(), store.userID)

	if n := len(store.assigned); n != 20 {
		t.Fatalf("недосланные SMS уже держат свои места — переразложить нужно все 20, got %d (LIMIT = %d)", n, store.limitAsked)
	}
}

// Телефон ровно на ёмкости обязан суметь перезабрать СВОЮ ЖЕ недосланную задачу: её слот
// занят ею самой, и для неё он не занят. Иначе последняя порция досылки встаёт до чужого
// sent — то же исключение, что o.id <> s.id в ClaimSmsForDevice (§8).
func TestRunPass_FullDeviceStillRepicksItsOwnUnhandedSms(t *testing.T) {
	store := newFakeStore(devicesWithCapacity(map[string]int32{"А": 1}), nil, balancer.LeastLoaded)
	store.addRevisableSms("А")
	store.deviceByName("А").queue = 1 // она же и занимает единственное место
	svc := newTestSmsService(store)

	svc.DispatchForUser(context.Background(), store.userID)

	if got := store.assignedNames(); got != "А" {
		t.Fatalf("своя недосланная задача должна переразложиться на тот же телефон, got %q", got)
	}
}
