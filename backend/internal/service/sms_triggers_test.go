package service

import (
	"context"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// spyTasks — фейковый DispatchTaskEnqueuer для триггеров §5. Триггер прохода не
// исполняет, он ставит задачу — поэтому здесь важен только сам факт постановки и её
// адресат. Раскладку (стадия 1) проверяет dispatch_test.go через RunPass.
type spyTasks struct {
	calls      int
	wakes      int
	lastUserID uuid.UUID
}

func (s *spyTasks) Wake() { s.wakes++ }

func (s *spyTasks) Enqueue(_ context.Context, userID uuid.UUID) error {
	s.calls++
	s.lastUserID = userID
	return nil
}

// --- Триггер 1: создание SMS (Send) ---

type fakeSmsRepoCreate struct{ SmsRepository }

func (f *fakeSmsRepoCreate) Create(_ context.Context, sms *entity.Sms) (*entity.Sms, error) {
	sms.ID = uuid.New()
	return sms, nil
}

// Триггер 1 (§5): создание SMS — появилась работа, проход обязан пойти по аккаунту
// отправителя.
func TestSend_DispatchesForUser(t *testing.T) {
	spy := &spyTasks{}
	svc := NewSmsService(passTx{}, &fakeSmsRepoCreate{}, noopSender{}, nil, nil, noopEventPublisher{}, nil, spy, zap.NewNop())
	userID := uuid.New()

	if _, err := svc.Send(context.Background(), userID, "hi", "+79990000000", nil, nil, nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if spy.calls != 1 {
		t.Fatalf("создание SMS — работа появилась, проход обязан пойти, got %d calls", spy.calls)
	}
	if spy.lastUserID != userID {
		t.Fatalf("проход должен идти по аккаунту отправителя, got %s want %s", spy.lastUserID, userID)
	}
}

// --- Триггер 2: отчёт устройства (UpdateDeviceTook) ---

// triggerFixture собирает SmsService+spy для проверки триггера 2. fromStatus — статус, с
// которого начинается переход (должен допускать переход в статус, что задаст сам тест).
// Владелец устройства (ownerID) намеренно ОТЛИЧАЕТСЯ от sessionUserID в params: триггер 2
// обязан использовать ТЕКУЩЕГО владельца устройства (DeviceLookup), а не зафиксированного
// владельца сессии.
func triggerFixture(fromStatus entity.SmsStatus) (svc *SmsService, spy *spyTasks, params UpdateDeviceTookParams, ownerID uuid.UUID) {
	smsID, deviceID, ownerID, sessionUserID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	repo := &fakeSmsRepoForUpdateTook{sms: &entity.Sms{ID: smsID, Status: fromStatus}}
	deviceLookup := &fakeDeviceLookup{owners: map[uuid.UUID]*uuid.UUID{deviceID: &ownerID}}
	spy = &spyTasks{}
	svc = NewSmsService(passTx{}, repo, noopSender{}, nil, deviceLookup, noopEventPublisher{}, nil, spy, zap.NewNop())
	params = UpdateDeviceTookParams{SmsID: smsID, UserID: sessionUserID, DeviceID: deviceID}
	return svc, spy, params, ownerID
}

// Триггер 2 (§5): место освобождает только отчёт об окончании работы устройства над SMS.
func TestUpdateDeviceTook_DispatchesOnSentAndSendError(t *testing.T) {
	for _, status := range []entity.SmsStatus{entity.SmsStatusSent, entity.SmsStatusSendError} {
		svc, spy, params, _ := triggerFixture(entity.SmsStatusProcessing)
		params.Status = status

		if err := svc.UpdateDeviceTook(context.Background(), params); err != nil {
			t.Fatalf("%s: unexpected error: %v", status, err)
		}
		if spy.calls != 1 {
			t.Fatalf("%s освобождает место — проход обязан пойти, got %d calls", status, spy.calls)
		}
	}
}

// processing места не освобождает: и pending, и processing входят в занятые (§2), отчёт
// лишь подтверждает, что задача дошла до телефона.
func TestUpdateDeviceTook_NoDispatchOnProcessing(t *testing.T) {
	svc, spy, params, _ := triggerFixture(entity.SmsStatusPending)
	params.Status = entity.SmsStatusProcessing

	if err := svc.UpdateDeviceTook(context.Background(), params); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if spy.calls != 0 {
		t.Fatal("processing — не триггер: мест не прибавилось")
	}
}

// delivered/delivery_error тоже не триггер: место сервер освободил раньше, на sent, а
// ответ оператора мест не прибавляет.
func TestUpdateDeviceTook_NoDispatchOnDeliveryReports(t *testing.T) {
	for _, status := range []entity.SmsStatus{entity.SmsStatusDelivered, entity.SmsStatusDeliveryError} {
		svc, spy, params, _ := triggerFixture(entity.SmsStatusSent)
		params.Status = status

		if err := svc.UpdateDeviceTook(context.Background(), params); err != nil {
			t.Fatalf("%s: unexpected error: %v", status, err)
		}
		if spy.calls != 0 {
			t.Fatalf("%s — не триггер: место освобождено раньше, на sent, got %d calls", status, spy.calls)
		}
	}
}

// Область — весь парк ТЕКУЩЕГО владельца устройства, а не зафиксированный владелец
// сессии: DispatchForUser зовётся по owner из DeviceLookup (§7, «Область прохода»).
func TestUpdateDeviceTook_DispatchesForCurrentDeviceOwner(t *testing.T) {
	svc, spy, params, ownerID := triggerFixture(entity.SmsStatusProcessing)
	params.Status = entity.SmsStatusSent

	if err := svc.UpdateDeviceTook(context.Background(), params); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if spy.lastUserID != ownerID {
		t.Fatalf("проход должен идти по текущему владельцу устройства, got %s want %s", spy.lastUserID, ownerID)
	}
	if spy.lastUserID == params.UserID {
		t.Fatal("владелец устройства и сессии в этом тесте разные нарочно — проход не должен опираться на params.UserID")
	}
}
