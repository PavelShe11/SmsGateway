package service

import (
	"context"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// spyPublisher — фейк SignalPublisher, который просто запоминает публикации.
// Заводится здесь в объёме, нужном для теста ниже; переиспользуется остальными
// тестами device_test.go, которым нужен только валидный SignalPublisher, не сама
// публикация (см. TestUnbindDevice_* выше).
type spyPublisher struct {
	published []struct {
		kind     string
		deviceID uuid.UUID
	}
}

func (s *spyPublisher) Publish(_ context.Context, kind string, deviceID uuid.UUID) error {
	s.published = append(s.published, struct {
		kind     string
		deviceID uuid.UUID
	}{kind, deviceID})
	return nil
}

// Обе ветки UnbindDevice — физическое удаление (SMS не было) и снятие владельца
// (SMS были) — обязаны разорвать соединение, где бы оно ни висело.
func TestUnbindDevice_PublishesKick(t *testing.T) {
	for _, hasSms := range []bool{false, true} {
		deviceID, userID := uuid.New(), uuid.New()
		signals := &spyPublisher{}
		smsRepo := &fakeUnbindSmsRepo{hasTookHistory: hasSms}
		deviceRepo := &fakeDeviceRepoForDelete{}
		simRepo := newFakeSimStoreForSync()
		userRepo := &fakeUnbindStrategyRepo{strategy: "reassign"}
		svc := NewDeviceService(DeviceDeps{
			DeviceRepo: deviceRepo, SimRepo: simRepo, SmsRepo: smsRepo,
			UserRepo: userRepo, Signals: signals, Events: noopEventPublisher{}, Log: zap.NewNop(),
		})

		if err := svc.UnbindDevice(context.Background(), deviceID, userID); err != nil {
			t.Fatalf("unbind (hasSms=%v): %v", hasSms, err)
		}
		if len(signals.published) != 1 || signals.published[0].kind != SignalKick {
			t.Fatalf("hasSms=%v: got %+v, want one kick", hasSms, signals.published)
		}
	}
}

// spyNotifier — фейк DeviceConnectionNotifier, который считает вызовы, не проверяя
// аргументы: PushConfig-тестам достаточно знать факт и число отправок.
type spyNotifier struct {
	configs int
	states  int
}

func (n *spyNotifier) SendConfig(uuid.UUID, uuid.UUID, string, string, int32) { n.configs++ }
func (n *spyNotifier) SendDeviceState(uuid.UUID, bool)                        { n.states++ }

// countingDeviceRepo — минимальный DeviceRepository для EditDevice/PushConfig: считает
// обращения к FindByIDRaw отдельно от результата, чтобы "foreign device" было видно по
// нулю вызовов, а не по пустому результату. FindByID/UpdateSettings — no-op заглушки,
// нужные EditDevice независимо от того, что именно проверяет конкретный тест.
type countingDeviceRepo struct {
	DeviceRepository
	findRawCalls int
	device       *entity.Device
}

func (r *countingDeviceRepo) FindByIDRaw(_ context.Context, _ uuid.UUID) (*entity.Device, error) {
	r.findRawCalls++
	if r.device == nil {
		return nil, apperr.ErrNotFound
	}
	return r.device, nil
}

func (r *countingDeviceRepo) FindByID(_ context.Context, _, _ uuid.UUID) (*entity.Device, error) {
	if r.device == nil {
		return &entity.Device{}, nil
	}
	return r.device, nil
}

func (r *countingDeviceRepo) UpdateSettings(context.Context, uuid.UUID, uuid.UUID, *bool, bool, *uuid.UUID, *string, *int32, *int32) error {
	return nil
}

// deviceServiceStubs — минимальное подмножество DeviceDeps, нужное тестам сигнала config
// (EditDevice/PushConfig): по аналогии с smsServiceStubs/newSmsServiceForTest в sms_test.go,
// отсутствующие поля дополняются нейтральными фейками, а не нулевыми значениями, чтобы
// вызов EditDevice/PushConfig не паниковал на неиспользуемых в конкретном тесте путях.
type deviceServiceStubs struct {
	signals    SignalPublisher
	notifier   DeviceConnectionNotifier
	locator    DeviceLocator
	deviceRepo DeviceRepository
	events     UserEventPublisher
}

func newDeviceServiceForTest(t *testing.T, stubs deviceServiceStubs) *DeviceService {
	t.Helper()
	if stubs.signals == nil {
		stubs.signals = &spyPublisher{}
	}
	if stubs.notifier == nil {
		stubs.notifier = &spyNotifier{}
	}
	if stubs.locator == nil {
		stubs.locator = fakeLocator{}
	}
	if stubs.deviceRepo == nil {
		stubs.deviceRepo = &countingDeviceRepo{}
	}
	if stubs.events == nil {
		stubs.events = noopEventPublisher{}
	}
	return NewDeviceService(DeviceDeps{
		DeviceRepo: stubs.deviceRepo,
		Signals:    stubs.signals,
		Notifier:   stubs.notifier,
		Locator:    stubs.locator,
		Events:     stubs.events,
		Log:        zap.NewNop(),
	})
}

// PATCH мог прийти на инстанс, который сокетом устройства не владеет: отправлять
// нужно через сигнал, а не в свой conns, иначе телефон просто ничего не получит.
func TestEditDevice_PublishesConfigInsteadOfDirectSend(t *testing.T) {
	signals := &spyPublisher{}
	notifier := &spyNotifier{}
	svc := newDeviceServiceForTest(t, deviceServiceStubs{signals: signals, notifier: notifier})
	capacity := int32(7)

	if _, err := svc.EditDevice(context.Background(), deviceID, userID, nil, nil, nil, &capacity, nil); err != nil {
		t.Fatalf("edit: %v", err)
	}

	if len(signals.published) != 1 || signals.published[0].kind != SignalConfig {
		t.Fatalf("got %+v, want one config signal", signals.published)
	}
	if notifier.configs != 0 || notifier.states != 0 {
		t.Fatal("EditDevice must not write to the socket directly anymore")
	}
}

// Переименование сокета не касается — конфиг телефону не менялся.
func TestEditDevice_NameOnlyPublishesNothing(t *testing.T) {
	signals := &spyPublisher{}
	svc := newDeviceServiceForTest(t, deviceServiceStubs{signals: signals})
	name := "новое имя"

	if _, err := svc.EditDevice(context.Background(), deviceID, userID, nil, nil, &name, nil, nil); err != nil {
		t.Fatalf("edit: %v", err)
	}
	if len(signals.published) != 0 {
		t.Fatalf("got %+v, want nothing published", signals.published)
	}
}

func TestPushConfig_ForeignDeviceSendsNothing(t *testing.T) {
	notifier := &spyNotifier{}
	repo := &countingDeviceRepo{}
	svc := newDeviceServiceForTest(t, deviceServiceStubs{
		notifier: notifier, deviceRepo: repo, locator: fakeLocator{},
	})

	svc.PushConfig(context.Background(), deviceID)

	if repo.findRawCalls != 0 || notifier.configs != 0 {
		t.Fatal("foreign device must cost neither a query nor a write")
	}
}

// Оба события идут парой: телефон принимает их независимо, и отдельного сигнала
// на каждое поле не заводится.
func TestPushConfig_LocalDeviceSendsConfigAndState(t *testing.T) {
	notifier := &spyNotifier{}
	svc := newDeviceServiceForTest(t, deviceServiceStubs{
		notifier:   notifier,
		deviceRepo: &countingDeviceRepo{device: &entity.Device{ID: deviceID, UserID: &userID, QueueCapacity: 7}},
		locator:    fakeLocator{local: map[uuid.UUID]bool{deviceID: true}},
	})

	svc.PushConfig(context.Background(), deviceID)

	if notifier.configs != 1 || notifier.states != 1 {
		t.Fatalf("got %d configs / %d states, want 1 and 1", notifier.configs, notifier.states)
	}
}

// Устройство успели отвязать, пока сигнал летел, — отправлять конфиг некому.
func TestPushConfig_UnboundDeviceSendsNothing(t *testing.T) {
	notifier := &spyNotifier{}
	svc := newDeviceServiceForTest(t, deviceServiceStubs{
		notifier:   notifier,
		deviceRepo: &countingDeviceRepo{device: &entity.Device{ID: deviceID, UserID: nil}},
		locator:    fakeLocator{local: map[uuid.UUID]bool{deviceID: true}},
	})

	svc.PushConfig(context.Background(), deviceID)

	if notifier.configs != 0 || notifier.states != 0 {
		t.Fatal("unbound device must not receive config")
	}
}
