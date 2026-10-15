package service

import (
	"context"
	"errors"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// fakeSmsRepoForDispatch — минимальный SmsRepository для тестов, которые обрываются до
// первого реального обращения к репозиторию (ошибки валидации в Send).
type fakeSmsRepoForDispatch struct {
	SmsRepository
}

type fakeSmsRepoForUpdateTook struct {
	SmsRepository
	sms *entity.Sms
}

func (f *fakeSmsRepoForUpdateTook) FindByID(ctx context.Context, id, userID uuid.UUID) (*entity.Sms, error) {
	return f.sms, nil
}
func (f *fakeSmsRepoForUpdateTook) UpdateDeviceTook(ctx context.Context, smsID, deviceID uuid.UUID, simTookID *uuid.UUID, status entity.SmsStatus, errMsg *string) (*entity.Sms, error) {
	return f.sms, nil
}

// passTx — Transactor без транзакции: просто вызывает fn. Юнит-тестам сервисов граница
// транзакции не важна — откат и коммит проверяются на настоящей БД.
type passTx struct{}

func (passTx) Do(ctx context.Context, fn func(ctx context.Context) error) error { return fn(ctx) }

type fakeDeviceLookup struct {
	device *entity.Device
	// owners — текущий владелец по device_id; отсутствие ключа = устройства нет (ErrNotFound).
	owners map[uuid.UUID]*uuid.UUID
}

func (f *fakeDeviceLookup) FindByIDRaw(ctx context.Context, id uuid.UUID) (*entity.Device, error) {
	return f.device, nil
}

func (f *fakeDeviceLookup) FindUserIDByDeviceID(ctx context.Context, deviceID uuid.UUID) (*uuid.UUID, error) {
	owner, ok := f.owners[deviceID]
	if !ok {
		return nil, apperr.ErrNotFound
	}
	return owner, nil
}

type fakeSimFinder struct {
	sims map[uuid.UUID]entity.Sim
	// byPhone — SIM пользователя по from_phone_number; ownership уже проверен запросом
	// (GetByUserIDAndPhoneNumber ищет среди SIM самого userID), фейку скоуп по userID
	// незачем повторять.
	byPhone map[string]entity.Sim
}

func (f *fakeSimFinder) GetByDeviceAndSlot(ctx context.Context, deviceID uuid.UUID, slot int32) (entity.Sim, error) {
	return entity.Sim{}, apperr.ErrNotFound
}

func (f *fakeSimFinder) GetByID(ctx context.Context, id uuid.UUID) (entity.Sim, error) {
	sim, ok := f.sims[id]
	if !ok {
		return entity.Sim{}, apperr.ErrNotFound
	}
	return sim, nil
}

func (f *fakeSimFinder) GetByUserIDAndPhoneNumber(ctx context.Context, userID uuid.UUID, phoneNumber string) (entity.Sim, error) {
	sim, ok := f.byPhone[phoneNumber]
	if !ok {
		return entity.Sim{}, apperr.ErrNotFound
	}
	return sim, nil
}

// noopEventPublisher — заглушка UserEventPublisher для тестов, которым не важна
// публикация sms/device-событий: nil-интерфейс паникует на вызове метода, а этой
// заглушке достаточно молча отработать.
type noopEventPublisher struct{}

func (noopEventPublisher) Publish(context.Context, string, uuid.UUID) error { return nil }

func (noopEventPublisher) PublishWithData(context.Context, string, uuid.UUID, string) error {
	return nil
}

// smsServiceStubs — необязательные зависимости SmsService для теста: нулевое поле
// получает безопасную заглушку, чтобы каждый тест указывал только то, что проверяет
// (см. dispatch_deliver_test.go, Task 4).
type smsServiceStubs struct {
	smsRepo      SmsRepository
	sender       SmsSender
	simFinder    SimFinder
	deviceLookup DeviceLookup
	events       UserEventPublisher
	webhooks     WebhookEnqueuer
	tasks        DispatchTaskEnqueuer
}

// dispatchServiceStubs — то же для DispatchService (проход и раздача заявок).
type dispatchServiceStubs struct {
	tx         Transactor
	store      DispatchStore
	locator    DeviceLocator
	signals    SignalPublisher
	deliveries DeliveryScheduler
}

func newDispatchServiceForTest(t *testing.T, stubs dispatchServiceStubs) *DispatchService {
	t.Helper()
	if stubs.tx == nil {
		stubs.tx = passTx{}
	}
	if stubs.locator == nil {
		stubs.locator = fakeLocator{}
	}
	if stubs.signals == nil {
		stubs.signals = &spyPublisher{}
	}
	if stubs.deliveries == nil {
		stubs.deliveries = &spyDeliveries{}
	}
	return NewDispatchService(stubs.tx, stubs.store, stubs.locator, stubs.signals, stubs.deliveries, zap.NewNop())
}

// spyDeliveries — фейковый DeliveryScheduler: запоминает устройства, по которым проход
// оставил заявку на доставку. store нужен одному тесту — убедиться, что заявка ставится
// уже ПОСЛЕ того, как fakeStore закрыл свой «лок».
type spyDeliveries struct {
	store                *fakeStore
	triggeredAfterCommit bool
	triggered            []uuid.UUID
}

func (s *spyDeliveries) Trigger(_ context.Context, deviceID uuid.UUID) {
	if s.store != nil && !s.store.locked {
		s.triggeredAfterCommit = true
	}
	s.triggered = append(s.triggered, deviceID)
}

func newSmsServiceForTest(t *testing.T, stubs smsServiceStubs) *SmsService {
	t.Helper()
	if stubs.smsRepo == nil {
		stubs.smsRepo = newHandRepo()
	}
	if stubs.sender == nil {
		stubs.sender = noopSender{}
	}
	if stubs.events == nil {
		stubs.events = noopEventPublisher{}
	}
	return NewSmsService(passTx{}, stubs.smsRepo, stubs.sender, stubs.simFinder, stubs.deviceLookup, stubs.events, stubs.webhooks, stubs.tasks, zap.NewNop())
}

// TestSend_RejectsForeignSendTarget — device_id/sim_id, не привязанные к аккаунту
// отправителя, должны отбиваться доменной ошибкой (400), а не доезжать до INSERT,
// где несуществующий ID даёт FK-нарушение (500), а чужой — молча уходит другому
// устройству этого же аккаунта.
func TestSend_RejectsForeignSendTarget(t *testing.T) {
	userID := uuid.New()
	otherUserID := uuid.New()
	ownDeviceID := uuid.New()
	foreignDeviceID := uuid.New()
	missingDeviceID := uuid.New()
	ownSimID := uuid.New()
	foreignSimID := uuid.New()

	deviceLookup := &fakeDeviceLookup{owners: map[uuid.UUID]*uuid.UUID{
		ownDeviceID:     &userID,
		foreignDeviceID: &otherUserID,
	}}
	simFinder := &fakeSimFinder{sims: map[uuid.UUID]entity.Sim{
		ownSimID:     {ID: ownSimID, DeviceID: &ownDeviceID},
		foreignSimID: {ID: foreignSimID, DeviceID: &foreignDeviceID},
	}}
	svc := NewSmsService(passTx{}, &fakeSmsRepoForDispatch{}, nil, simFinder, deviceLookup, noopEventPublisher{}, nil, nil, zap.NewNop())

	tests := []struct {
		name     string
		deviceID *uuid.UUID
		simID    *uuid.UUID
		want     error
	}{
		{"device of another account", &foreignDeviceID, nil, apperr.ErrDeviceNotOwned},
		{"device does not exist", &missingDeviceID, nil, apperr.ErrDeviceNotOwned},
		{"sim of another account", nil, &foreignSimID, apperr.ErrSimNotOwned},
		{"sim does not exist", nil, &uuid.Nil, apperr.ErrSimNotOwned},
		{"sim is not in the given device", &ownDeviceID, &foreignSimID, apperr.ErrSimNotOnDevice},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := svc.Send(context.Background(), userID, "hi", "+79990000000", tt.deviceID, tt.simID, nil)
			if !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
		})
	}
}

// TestUpdateDeviceTook_DoesNotDispatchToUnboundDevice — регрессионный тест на гонку дублей:
// если устройство отвязали/переехало к другому аккаунту МЕЖДУ claim'ом SMS и этим PATCH,
// диспетчеризация не должна опираться на фиксированного владельца сессии (params.UserID),
// а обязана смотреть на РЕАЛЬНОГО текущего владельца через DeviceLookup — и, если владельца
// нет вовсе (устройство отвязано/удалено), проход не запускать.
func TestUpdateDeviceTook_DoesNotDispatchToUnboundDevice(t *testing.T) {
	deviceID := uuid.New()
	smsID := uuid.New()
	sessionUserID := uuid.New()

	smsRepo := &fakeSmsRepoForUpdateTook{sms: &entity.Sms{ID: smsID, Status: entity.SmsStatusProcessing}}
	deviceLookup := &fakeDeviceLookup{} // owners пуст — владельца устройства нет (ErrNotFound)
	spy := &spyTasks{}
	svc := NewSmsService(passTx{}, smsRepo, noopSender{}, nil, deviceLookup, noopEventPublisher{}, nil, spy, zap.NewNop())

	err := svc.UpdateDeviceTook(context.Background(), UpdateDeviceTookParams{
		SmsID:    smsID,
		UserID:   sessionUserID,
		DeviceID: deviceID,
		Status:   entity.SmsStatusSent,
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if spy.calls != 0 {
		t.Fatalf("must not dispatch when the device's current owner cannot be resolved (unbound/deleted), got %d calls", spy.calls)
	}
}
