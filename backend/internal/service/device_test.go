package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type fakeDeviceRepoOnline struct {
	DeviceRepository
	onlineCalledWith uuid.UUID
	onlineConnID     uuid.UUID
	onlineInstanceID string
}

func (f *fakeDeviceRepoOnline) SetOnline(ctx context.Context, id, connID uuid.UUID, instanceID string) error {
	f.onlineCalledWith = id
	f.onlineConnID = connID
	f.onlineInstanceID = instanceID
	return nil
}

type fakeConnectionNotifier struct {
	configCalledFor      uuid.UUID
	configPanelURL       string
	configCapacity       int32
	deviceStateCalledFor uuid.UUID
	deviceStateValue     bool
}

func (f *fakeConnectionNotifier) SendConfig(deviceID, userID uuid.UUID, panelURL, version, name string, queueCapacity int32) {
	f.configCalledFor = deviceID
	f.configPanelURL = panelURL
	f.configCapacity = queueCapacity
}
func (f *fakeConnectionNotifier) SendDeviceState(deviceID uuid.UUID, isActive bool) {
	f.deviceStateCalledFor = deviceID
	f.deviceStateValue = isActive
}

type fakeDeviceRepoUpdateSettings struct {
	DeviceRepository
	called      bool
	gotCapacity *int32
	gotWeight   *int32
	before      *entity.Device
	findCalled  bool
}

func (f *fakeDeviceRepoUpdateSettings) UpdateSettings(_ context.Context, _, _ uuid.UUID, _ *bool, _ bool, _ *uuid.UUID, _ *string, queueCapacity *int32, balancerWeight *int32) error {
	f.called = true
	f.gotCapacity = queueCapacity
	f.gotWeight = balancerWeight
	return nil
}

// Границы ёмкости — бизнес-правило (§2 docs/sms-dispatch-design.md), а не деталь HTTP:
// хендлер лишь оборачивает apperr.ErrInvalidQueueCapacity в 400, сама проверка живёт здесь.
func TestEditDevice_QueueCapacityOutOfRange(t *testing.T) {
	for _, capacity := range []int32{0, -1, 201} {
		repo := &fakeDeviceRepoUpdateSettings{}
		svc := NewDeviceService(DeviceDeps{Tx: passTx{}, DeviceRepo: repo, Log: zap.NewNop()})

		_, err := svc.EditDevice(context.Background(), uuid.New(), uuid.New(), nil, nil, nil, &capacity, nil)
		if !errors.Is(err, apperr.ErrInvalidQueueCapacity) {
			t.Fatalf("capacity=%d: expected ErrInvalidQueueCapacity, got %v", capacity, err)
		}
		if repo.called {
			t.Fatalf("capacity=%d: must be rejected before reaching the repo", capacity)
		}
	}
}

func TestEditDevice_QueueCapacityBoundsAccepted(t *testing.T) {
	for _, capacity := range []int32{1, 200} {
		repo := &fakeDeviceRepoUpdateSettings{}
		svc := NewDeviceService(DeviceDeps{Tx: passTx{}, DeviceRepo: repo, Notifier: &fakeConnectionNotifier{}, Signals: &spyPublisher{}, Log: zap.NewNop()})

		if _, err := svc.EditDevice(context.Background(), uuid.New(), uuid.New(), nil, nil, nil, &capacity, nil); err != nil {
			t.Fatalf("capacity=%d: unexpected error %v", capacity, err)
		}
		if !repo.called || repo.gotCapacity == nil || *repo.gotCapacity != capacity {
			t.Fatalf("capacity=%d: must reach the repo", capacity)
		}
	}
}

// Поле не прислали — не менять: nil должен доехать до репо как nil, а не как повод
// применить проверку границ (иначе PATCH с одним is_active падал бы с 400 на пустом месте).
func TestEditDevice_QueueCapacityOmittedSkipsValidation(t *testing.T) {
	repo := &fakeDeviceRepoUpdateSettings{}
	svc := NewDeviceService(DeviceDeps{Tx: passTx{}, DeviceRepo: repo, Log: zap.NewNop()})

	if _, err := svc.EditDevice(context.Background(), uuid.New(), uuid.New(), nil, nil, nil, nil, nil); err != nil {
		t.Fatalf("nil capacity must not trigger the bounds check, got %v", err)
	}
	if !repo.called || repo.gotCapacity != nil {
		t.Fatal("nil capacity must reach the repo as nil")
	}
}

// Ноль запрещён: исключение устройства делает is_active, а два переключателя с
// одинаковым эффектом только путают (§2, §4).
func TestEditDevice_RejectsWeightOutOfRange(t *testing.T) {
	for _, weight := range []int32{0, -1, 101} {
		repo := &fakeDeviceRepoUpdateSettings{}
		svc := NewDeviceService(DeviceDeps{Tx: passTx{}, DeviceRepo: repo, Log: zap.NewNop()})

		_, err := svc.EditDevice(context.Background(), uuid.New(), uuid.New(), nil, nil, nil, nil, &weight)
		if !errors.Is(err, apperr.ErrInvalidBalancerWeight) {
			t.Fatalf("вес %d должен отвергаться, got %v", weight, err)
		}
		if repo.called {
			t.Fatalf("weight=%d: must be rejected before reaching the repo", weight)
		}
	}
}

func TestEditDevice_AcceptsWeightBounds(t *testing.T) {
	for _, weight := range []int32{1, 100} {
		repo := &fakeDeviceRepoUpdateSettings{}
		svc := NewDeviceService(DeviceDeps{Tx: passTx{}, DeviceRepo: repo, Notifier: &fakeConnectionNotifier{}, Log: zap.NewNop()})

		if _, err := svc.EditDevice(context.Background(), uuid.New(), uuid.New(), nil, nil, nil, nil, &weight); err != nil {
			t.Fatalf("вес %d должен приниматься: %v", weight, err)
		}
		if !repo.called || repo.gotWeight == nil || *repo.gotWeight != weight {
			t.Fatalf("weight=%d: must reach the repo", weight)
		}
	}
}

// Вес — настройка сервера, до телефона она не доходит вовсе (§4): SendConfig/SendDeviceState
// не должны срабатывать на изменение одного только веса.
func TestEditDevice_WeightDoesNotReachDevice(t *testing.T) {
	deviceID := uuid.New()
	repo := &fakeDeviceRepoUpdateSettings{}
	notifier := &fakeConnectionNotifier{}
	svc := NewDeviceService(DeviceDeps{Tx: passTx{}, DeviceRepo: repo, Notifier: notifier, PanelURL: "http://panel.local", Version: "1.0.0", Log: zap.NewNop()})

	weight := int32(5)
	if _, err := svc.EditDevice(context.Background(), deviceID, uuid.New(), nil, nil, nil, nil, &weight); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if notifier.configCalledFor != uuid.Nil {
		t.Fatal("изменение веса не должно слать server:config")
	}
	if notifier.deviceStateCalledFor != uuid.Nil {
		t.Fatal("изменение веса не должно слать device_state")
	}
}

// EditDevice публикует сигнал config устройству только на реальном изменении поля — та же
// логика, что раньше жила в handler'е (см. EditDevice в devices.go до переноса): что
// отправить устройству при смене настроек — бизнес-решение, а не HTTP-оркестрация. Сама
// доставка идёт через сигнал (Task 5), а не в свой notifier напрямую — PATCH мог прийти на
// инстанс, не владеющий сокетом устройства.
func TestEditDevice_PushesStateAndConfigOnChange(t *testing.T) {
	deviceID := uuid.New()
	repo := &fakeDeviceRepoUpdateSettings{}
	signals := &spyPublisher{}
	svc := NewDeviceService(DeviceDeps{Tx: passTx{}, DeviceRepo: repo, Signals: signals, PanelURL: "http://panel.local", Version: "1.0.0", Log: zap.NewNop()})

	isActive := true
	capacity := int32(50)
	if _, err := svc.EditDevice(context.Background(), deviceID, uuid.New(), &isActive, nil, nil, &capacity, nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(signals.published) != 1 || signals.published[0].kind != SignalConfig || signals.published[0].deviceID != deviceID {
		t.Fatalf("expected one config signal for %s, got %+v", deviceID, signals.published)
	}
}

// Имя тоже уходит на телефон через server:config (там его показывает "Привязано как"),
// поэтому переименование обязано опубликовать сигнал config так же, как is_active/
// queue_capacity — но доставка по-прежнему идёт через сигнал, а не прямым вызовом
// notifier'а (PATCH мог прийти на инстанс, не владеющий сокетом устройства).
func TestEditDevice_NamePushesConfigSignalNotDirectly(t *testing.T) {
	repo := &fakeDeviceRepoUpdateSettings{}
	notifier := &fakeConnectionNotifier{}
	signals := &spyPublisher{}
	svc := NewDeviceService(DeviceDeps{Tx: passTx{}, DeviceRepo: repo, Notifier: notifier, Signals: signals, PanelURL: "http://panel.local", Version: "1.0.0", Log: zap.NewNop()})

	name := "phone"
	if _, err := svc.EditDevice(context.Background(), uuid.New(), uuid.New(), nil, nil, &name, nil, nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if notifier.deviceStateCalledFor != uuid.Nil || notifier.configCalledFor != uuid.Nil {
		t.Fatalf("EditDevice must not write to the socket directly, got state=%s config=%s",
			notifier.deviceStateCalledFor, notifier.configCalledFor)
	}
	if len(signals.published) != 1 || signals.published[0].kind != SignalConfig {
		t.Fatalf("expected one config signal, got %+v", signals.published)
	}
}

func TestDeviceService_Connect_SetsOnlineAndPushesConfigAndState(t *testing.T) {
	deviceID := uuid.New()
	repo := &fakeDeviceRepoOnline{}
	notifier := &fakeConnectionNotifier{}
	svc := NewDeviceService(DeviceDeps{
		Tx: passTx{}, DeviceRepo: repo, Notifier: notifier,
		InstanceID: "test-instance", PanelURL: "http://panel.local", Version: "1.0.0", Log: zap.NewNop(),
	})

	device := &entity.Device{ID: deviceID, IsActive: true}
	connID := uuid.New()
	if err := svc.Connect(context.Background(), device, uuid.New(), connID); err != nil {
		t.Fatalf("Connect failed: %v", err)
	}

	if repo.onlineCalledWith != deviceID || repo.onlineConnID != connID {
		t.Fatalf("expected SetOnline(%s, %s), got (%s, %s)", deviceID, connID, repo.onlineCalledWith, repo.onlineConnID)
	}
	if repo.onlineInstanceID != "test-instance" {
		t.Fatalf("expected SetOnline instanceID=test-instance, got %q", repo.onlineInstanceID)
	}
	if notifier.configCalledFor != deviceID {
		t.Fatalf("expected SendConfig for %s", deviceID)
	}
	if notifier.deviceStateCalledFor != deviceID {
		t.Fatalf("expected SendDeviceState for %s", deviceID)
	}
}

type fakeSessionRepoForAuth struct {
	session *entity.DeviceSession
}

func (f *fakeSessionRepoForAuth) FindByTokenHash(ctx context.Context, tokenHash string) (*entity.DeviceSession, error) {
	if f.session == nil {
		return nil, apperr.ErrNotFound
	}
	return f.session, nil
}
func (f *fakeSessionRepoForAuth) Upsert(ctx context.Context, deviceID, userID uuid.UUID, tokenHash string) (*entity.DeviceSession, error) {
	return nil, nil
}

type fakeDeviceRepoForAuth struct {
	DeviceRepository
	device *entity.Device
}

func (f *fakeDeviceRepoForAuth) FindByIDRaw(ctx context.Context, id uuid.UUID) (*entity.Device, error) {
	return f.device, nil
}

func TestFindByToken_ReturnsSessionAndDevice(t *testing.T) {
	deviceID := uuid.New()
	userID := uuid.New()
	sessionRepo := &fakeSessionRepoForAuth{session: &entity.DeviceSession{DeviceID: deviceID, UserID: userID, TokenHash: "hash"}}
	deviceRepo := &fakeDeviceRepoForAuth{device: &entity.Device{ID: deviceID}}
	svc := NewDeviceService(DeviceDeps{Tx: passTx{}, DeviceRepo: deviceRepo, SessionRepo: sessionRepo, Log: zap.NewNop()})

	device, session, err := svc.FindByToken(context.Background(), "plaintext-matching-hash")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if session.UserID != userID {
		t.Fatalf("expected session.UserID=%s, got %s", userID, session.UserID)
	}
	if device.ID != deviceID {
		t.Fatalf("expected device.ID=%s, got %s", deviceID, device.ID)
	}
}

type fakeBindingRepo struct {
	session *entity.DeviceBindingSession
	lockErr error       // что вернёт LockUnbound (ErrNotFound — сессия уже привязана)
	marked  []uuid.UUID // device_id, переданные в MarkBound
}

func (f *fakeBindingRepo) Create(ctx context.Context, userID uuid.UUID, expiresAt time.Time) (*entity.DeviceBindingSession, error) {
	return f.session, nil
}
func (f *fakeBindingRepo) LockUnbound(ctx context.Context, id uuid.UUID) (*entity.DeviceBindingSession, error) {
	if f.lockErr != nil {
		return nil, f.lockErr
	}
	return f.session, nil
}
func (f *fakeBindingRepo) MarkBound(ctx context.Context, id, deviceID uuid.UUID) error {
	f.marked = append(f.marked, deviceID)
	return nil
}
func (f *fakeBindingRepo) FindForUser(ctx context.Context, id, userID uuid.UUID) (*entity.DeviceBindingSession, error) {
	return f.session, nil
}

type fakeDeviceRepoForBind struct {
	DeviceRepository
	byAndroidID  *entity.Device
	createCalled bool
	ownerSetTo   *uuid.UUID
	provisioned  []provisionCall
}

type provisionCall struct {
	deviceID uuid.UUID
	userID   uuid.UUID
	name     string
}

func (f *fakeDeviceRepoForBind) FindByAndroidID(ctx context.Context, androidID string) (*entity.Device, error) {
	if f.byAndroidID == nil {
		return nil, apperr.ErrNotFound
	}
	return f.byAndroidID, nil
}
func (f *fakeDeviceRepoForBind) Create(ctx context.Context, userID uuid.UUID, shortID, androidID string) (*entity.Device, error) {
	f.createCalled = true
	return &entity.Device{ID: uuid.New(), AndroidID: &androidID}, nil
}

func (f *fakeDeviceRepoForBind) ProvisionSettings(ctx context.Context, deviceID, userID uuid.UUID, name string) error {
	f.provisioned = append(f.provisioned, provisionCall{deviceID, userID, name})
	return nil
}

// FindByID — дочитывание устройства после провижининга; фейку достаточно вернуть
// строку с тем же id, содержимое настроек здесь не проверяется.
func (f *fakeDeviceRepoForBind) FindByID(ctx context.Context, id, userID uuid.UUID) (*entity.Device, error) {
	return &entity.Device{ID: id, UserID: &userID}, nil
}
func (f *fakeDeviceRepoForBind) SetOwner(ctx context.Context, deviceID uuid.UUID, userID *uuid.UUID) error {
	f.ownerSetTo = userID
	return nil
}

type fakeSessionRepoForBind struct{ fakeSessionRepoForAuth }

func (f *fakeSessionRepoForBind) Upsert(ctx context.Context, deviceID, userID uuid.UUID, tokenHash string) (*entity.DeviceSession, error) {
	return &entity.DeviceSession{DeviceID: deviceID, UserID: userID, TokenHash: tokenHash}, nil
}

func TestBindDeviceByID_SameAccountRebind_ReusesDeviceRow(t *testing.T) {
	userID := uuid.New()
	existingDeviceID := uuid.New()
	bindingSession := &entity.DeviceBindingSession{ID: uuid.New(), UserID: userID, ExpiresAt: time.Now().Add(time.Minute)}

	bindingRepo := &fakeBindingRepo{session: bindingSession}
	androidID := "abc123"
	deviceRepo := &fakeDeviceRepoForBind{byAndroidID: &entity.Device{ID: existingDeviceID, AndroidID: &androidID}}
	sessionRepo := &fakeSessionRepoForBind{}
	svc := NewDeviceService(DeviceDeps{
		Tx: passTx{}, DeviceRepo: deviceRepo, BindingRepo: bindingRepo, SessionRepo: sessionRepo,
		SmsRepo: &fakeUnbindSmsRepo{}, Log: zap.NewNop(),
	})

	device, token, _, err := svc.BindDeviceByID(context.Background(), bindingSession.ID, "My phone", "abc123")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if device.ID != existingDeviceID {
		t.Fatalf("expected to reuse existing device row %s, got %s", existingDeviceID, device.ID)
	}
	if deviceRepo.createCalled {
		t.Fatalf("should not create a new devices row on rebind")
	}
	if token == "" {
		t.Fatalf("expected a fresh token")
	}
	if deviceRepo.ownerSetTo == nil || *deviceRepo.ownerSetTo != userID {
		t.Fatalf("expected devices.user_id to be set back to %s", userID)
	}
}

func TestBindDeviceByID_ReturnsStaleAnchorOwnersOnRebind(t *testing.T) {
	userID := uuid.New()
	existingDeviceID := uuid.New()
	bindingSession := &entity.DeviceBindingSession{ID: uuid.New(), UserID: userID, ExpiresAt: time.Now().Add(time.Minute)}
	androidID := "abc123"
	staleOwner := uuid.New()

	deviceRepo := &fakeDeviceRepoForBind{byAndroidID: &entity.Device{ID: existingDeviceID, AndroidID: &androidID}}
	svc := NewDeviceService(DeviceDeps{
		Tx: passTx{}, DeviceRepo: deviceRepo, BindingRepo: &fakeBindingRepo{session: bindingSession},
		SessionRepo: &fakeSessionRepoForBind{}, SmsRepo: &fakeUnbindSmsRepo{staleAnchorOwners: []uuid.UUID{staleOwner}},
		Log: zap.NewNop(),
	})

	_, _, staleOwners, err := svc.BindDeviceByID(context.Background(), bindingSession.ID, "My phone", androidID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(staleOwners) != 1 || staleOwners[0] != staleOwner {
		t.Fatalf("expected [%s], got %v", staleOwner, staleOwners)
	}
}

// Обе ветки BindDeviceByID — переиспользование существующей строки железа и создание
// новой — обязаны завести настройки для привязывающего аккаунта. Ветка, забывшая это
// сделать, оставит устройство без строки настроек, и owner-scoped чтения его не увидят.
func TestBindDeviceByID_ProvisionsSettingsForBindingUser(t *testing.T) {
	androidID := "abc123"
	existing := &entity.Device{ID: uuid.New(), AndroidID: &androidID}

	cases := []struct {
		name        string
		byAndroidID *entity.Device
	}{
		{"rebind existing hardware", existing},
		{"brand new device", nil},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			userID := uuid.New()
			bindingSession := &entity.DeviceBindingSession{
				ID: uuid.New(), UserID: userID, ExpiresAt: time.Now().Add(time.Minute),
			}
			deviceRepo := &fakeDeviceRepoForBind{byAndroidID: c.byAndroidID}
			svc := NewDeviceService(DeviceDeps{
				Tx: passTx{}, DeviceRepo: deviceRepo,
				BindingRepo: &fakeBindingRepo{session: bindingSession},
				SessionRepo: &fakeSessionRepoForBind{},
				SmsRepo:     &fakeUnbindSmsRepo{},

				Log: zap.NewNop(),
			})

			device, _, _, err := svc.BindDeviceByID(context.Background(), bindingSession.ID, "My phone", androidID)
			if err != nil {
				t.Fatalf("bind: %v", err)
			}
			if len(deviceRepo.provisioned) != 1 {
				t.Fatalf("expected exactly one provisioning call, got %d", len(deviceRepo.provisioned))
			}
			got := deviceRepo.provisioned[0]
			if got.userID != userID {
				t.Fatalf("settings must be provisioned for the binding account %s, got %s", userID, got.userID)
			}
			if got.deviceID != device.ID {
				t.Fatalf("settings must be provisioned for device %s, got %s", device.ID, got.deviceID)
			}
			if got.name != "My phone" {
				t.Fatalf("name must come from the bind request, got %q", got.name)
			}
		})
	}
}

func TestBindDeviceByID_ForeignOwner_Rejected(t *testing.T) {
	bindingUserID := uuid.New()
	foreignUserID := uuid.New()
	androidID := "abc123"
	bindingSession := &entity.DeviceBindingSession{ID: uuid.New(), UserID: bindingUserID, ExpiresAt: time.Now().Add(time.Minute)}

	bindingRepo := &fakeBindingRepo{session: bindingSession}
	deviceRepo := &fakeDeviceRepoForBind{byAndroidID: &entity.Device{ID: uuid.New(), AndroidID: &androidID, UserID: &foreignUserID}}
	svc := NewDeviceService(DeviceDeps{
		Tx: passTx{}, DeviceRepo: deviceRepo, BindingRepo: bindingRepo, SessionRepo: &fakeSessionRepoForBind{}, Log: zap.NewNop(),
	})

	_, _, _, err := svc.BindDeviceByID(context.Background(), bindingSession.ID, "My phone", androidID)

	if !errors.Is(err, apperr.ErrDeviceBoundToAnotherAccount) {
		t.Fatalf("expected ErrDeviceBoundToAnotherAccount, got %v", err)
	}
	if deviceRepo.createCalled {
		t.Fatalf("must not create a device row when android_id belongs to another account")
	}
	if deviceRepo.ownerSetTo != nil {
		t.Fatalf("must not touch ownership of a foreign-owned device")
	}
	if len(bindingRepo.marked) != 0 {
		t.Fatalf("rejected bind must not mark the session, marked %v", bindingRepo.marked)
	}
}

func newBindSvc(bindingRepo *fakeBindingRepo, deviceRepo *fakeDeviceRepoForBind) *DeviceService {
	return NewDeviceService(DeviceDeps{
		Tx: passTx{}, DeviceRepo: deviceRepo, BindingRepo: bindingRepo,
		SessionRepo: &fakeSessionRepoForBind{}, SmsRepo: &fakeUnbindSmsRepo{}, Log: zap.NewNop(),
	})
}

// Успешная привязка помечает сессию устройством: от этого UPDATE срабатывает триггер bound:*.
func TestBindDeviceByID_MarksSessionBoundWithDevice(t *testing.T) {
	bindingRepo := &fakeBindingRepo{session: &entity.DeviceBindingSession{
		ID: uuid.New(), UserID: uuid.New(), ExpiresAt: time.Now().Add(time.Minute)}}
	svc := newBindSvc(bindingRepo, &fakeDeviceRepoForBind{})

	device, _, _, err := svc.BindDeviceByID(context.Background(), bindingRepo.session.ID, "My phone", "")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(bindingRepo.marked) != 1 || bindingRepo.marked[0] != device.ID {
		t.Fatalf("session must be marked bound with %s, marked %v", device.ID, bindingRepo.marked)
	}
}

// Истёкшая сессия: ErrNotFound, устройство не создаётся, строку не трогаем, уберёт cron.
func TestBindDeviceByID_ExpiredSession_NotFound(t *testing.T) {
	bindingRepo := &fakeBindingRepo{session: &entity.DeviceBindingSession{
		ID: uuid.New(), UserID: uuid.New(), ExpiresAt: time.Now().Add(-time.Minute)}}
	deviceRepo := &fakeDeviceRepoForBind{}
	svc := newBindSvc(bindingRepo, deviceRepo)

	_, _, _, err := svc.BindDeviceByID(context.Background(), bindingRepo.session.ID, "My phone", "")

	if !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	if deviceRepo.createCalled || len(bindingRepo.marked) != 0 {
		t.Fatalf("expired session must change nothing (created=%v marked=%v)", deviceRepo.createCalled, bindingRepo.marked)
	}
}

// Уже привязанная ссылка (LockUnbound не нашёл непривязанной): второе устройство отвергается.
func TestBindDeviceByID_AlreadyBound_NotFound(t *testing.T) {
	bindingRepo := &fakeBindingRepo{lockErr: apperr.ErrNotFound}
	deviceRepo := &fakeDeviceRepoForBind{}
	svc := newBindSvc(bindingRepo, deviceRepo)

	_, _, _, err := svc.BindDeviceByID(context.Background(), uuid.New(), "My phone", "")

	if !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	if deviceRepo.createCalled {
		t.Fatal("second device must not be created for an already bound session")
	}
}

// fakeUnbindSmsRepo моделирует реальное поведение БД: hasTookHistory — устройство
// реально забирало SMS в работу (device_took_id, никакая стратегия это не трогает),
// hasPendingRef — ещё не забранная pending SMS, адресованная этому устройству через
// device_id. "reassign" зануляет device_id (снимает hasPendingRef), "cancel"/"hold" —
// намеренно нет (см. queries/sms.sql DeviceHasAnySms). SIM-половина (simHasAny,
// simStrategyCalledWith) — то же самое, но для sms.sim_id/sim_took_id.
type fakeUnbindSmsRepo struct {
	hasTookHistory  bool
	hasPendingRef   bool
	cancelCalledFor uuid.UUID

	simHasAny             bool
	simStrategyCalledWith string

	staleAnchorOwners    []uuid.UUID // Task 5: настраивается тестом, по умолчанию nil
	staleSimAnchorOwners []uuid.UUID // Task 5: настраивается тестом, по умолчанию nil
}

func (f *fakeUnbindSmsRepo) DeviceHasAnySms(ctx context.Context, deviceID uuid.UUID) (bool, error) {
	return f.hasTookHistory || f.hasPendingRef, nil
}
func (f *fakeUnbindSmsRepo) ApplyUnbindStrategy(ctx context.Context, deviceID, userID uuid.UUID, strategy string) error {
	switch strategy {
	case "cancel":
		f.cancelCalledFor = deviceID
	case "reassign":
		f.hasPendingRef = false
	}
	return nil
}
func (f *fakeUnbindSmsRepo) SimHasAnySms(ctx context.Context, simID uuid.UUID) (bool, error) {
	return f.simHasAny, nil
}
func (f *fakeUnbindSmsRepo) ApplySimUnbindStrategy(ctx context.Context, simID, userID uuid.UUID, strategy string) error {
	f.simStrategyCalledWith = strategy
	return nil
}
func (f *fakeUnbindSmsRepo) FindStaleAnchorOwners(ctx context.Context, deviceID, excludeUserID uuid.UUID) ([]uuid.UUID, error) {
	return f.staleAnchorOwners, nil
}
func (f *fakeUnbindSmsRepo) FindStaleSimAnchorOwners(ctx context.Context, simID, excludeUserID uuid.UUID) ([]uuid.UUID, error) {
	return f.staleSimAnchorOwners, nil
}

type fakeDeviceRepoForDelete struct {
	DeviceRepository
	hardDeleteCalled bool
	setOwnerCalled   bool
	ownerSetTo       *uuid.UUID
}

// FindByID — UnbindDevice снимает снимок ДО удаления/отвязки (Task 6, device:delete);
// содержимое неважно для этих тестов, важен только успешный лукап.
func (f *fakeDeviceRepoForDelete) FindByID(ctx context.Context, id, userID uuid.UUID) (*entity.Device, error) {
	return &entity.Device{ID: id, UserID: &userID}, nil
}

func (f *fakeDeviceRepoForDelete) Delete(ctx context.Context, id, userID uuid.UUID) error {
	f.hardDeleteCalled = true
	return nil
}
func (f *fakeDeviceRepoForDelete) SetOwner(ctx context.Context, deviceID uuid.UUID, userID *uuid.UUID) error {
	f.setOwnerCalled = true
	f.ownerSetTo = userID
	return nil
}

func TestUnbindDevice_NoHistory_HardDeletes(t *testing.T) {
	deviceID := uuid.New()
	userID := uuid.New()
	smsRepo := &fakeUnbindSmsRepo{}
	deviceRepo := &fakeDeviceRepoForDelete{}
	simRepo := newFakeSimStoreForSync()
	userRepo := &fakeUnbindStrategyRepo{strategy: "reassign"}
	signals := &spyPublisher{}
	svc := NewDeviceService(DeviceDeps{
		Tx: passTx{}, DeviceRepo: deviceRepo, SimRepo: simRepo, SmsRepo: smsRepo,
		UserRepo: userRepo, Signals: signals, Log: zap.NewNop(),
	})

	err := svc.UnbindDevice(context.Background(), deviceID, userID)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !deviceRepo.hardDeleteCalled {
		t.Fatalf("expected hard delete for a never-used device")
	}
	if deviceRepo.setOwnerCalled {
		t.Fatalf("hard-deleted device should not also get SetOwner(nil) called")
	}
}

func TestUnbindDevice_WithHistory_RetainsAndAppliesStrategy(t *testing.T) {
	deviceID := uuid.New()
	userID := uuid.New()
	smsRepo := &fakeUnbindSmsRepo{hasTookHistory: true}
	deviceRepo := &fakeDeviceRepoForDelete{}
	simRepo := newFakeSimStoreForSync()
	userRepo := &fakeUnbindStrategyRepo{strategy: "cancel"}
	signals := &spyPublisher{}
	svc := NewDeviceService(DeviceDeps{
		Tx: passTx{}, DeviceRepo: deviceRepo, SimRepo: simRepo, SmsRepo: smsRepo,
		UserRepo: userRepo, Signals: signals, Log: zap.NewNop(),
	})

	err := svc.UnbindDevice(context.Background(), deviceID, userID)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if deviceRepo.hardDeleteCalled {
		t.Fatalf("device with sms history must not be hard-deleted")
	}
	if smsRepo.cancelCalledFor != deviceID {
		t.Fatalf("expected cancel strategy to be applied for device %s", deviceID)
	}
	if !deviceRepo.setOwnerCalled {
		t.Fatalf("expected SetOwner to be called to clear devices.user_id on soft unbind")
	}
	if deviceRepo.ownerSetTo != nil {
		t.Fatalf("expected devices.user_id to be cleared to nil, got %v", *deviceRepo.ownerSetTo)
	}
}

func TestUnbindDevice_PendingUntakenSms_CancelStrategy_PreventsHardDelete(t *testing.T) {
	deviceID := uuid.New()
	userID := uuid.New()
	smsRepo := &fakeUnbindSmsRepo{hasPendingRef: true}
	deviceRepo := &fakeDeviceRepoForDelete{}
	simRepo := newFakeSimStoreForSync()
	userRepo := &fakeUnbindStrategyRepo{strategy: "cancel"}
	signals := &spyPublisher{}
	svc := NewDeviceService(DeviceDeps{
		Tx: passTx{}, DeviceRepo: deviceRepo, SimRepo: simRepo, SmsRepo: smsRepo,
		UserRepo: userRepo, Signals: signals, Log: zap.NewNop(),
	})

	err := svc.UnbindDevice(context.Background(), deviceID, userID)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if smsRepo.cancelCalledFor != deviceID {
		t.Fatalf("expected cancel strategy to be applied for device %s", deviceID)
	}
	if deviceRepo.hardDeleteCalled {
		t.Fatalf("device with a still-pending device_id reference must not be hard-deleted — that would silently discard the cancel strategy")
	}
	if !deviceRepo.setOwnerCalled {
		t.Fatalf("expected soft unbind (SetOwner nil) to preserve the canceled sms's device_id reference")
	}
}

func TestUnbindDevice_PendingUntakenSms_ReassignStrategy_AllowsHardDelete(t *testing.T) {
	deviceID := uuid.New()
	userID := uuid.New()
	smsRepo := &fakeUnbindSmsRepo{hasPendingRef: true}
	deviceRepo := &fakeDeviceRepoForDelete{}
	simRepo := newFakeSimStoreForSync()
	userRepo := &fakeUnbindStrategyRepo{strategy: "reassign"}
	signals := &spyPublisher{}
	svc := NewDeviceService(DeviceDeps{
		Tx: passTx{}, DeviceRepo: deviceRepo, SimRepo: simRepo, SmsRepo: smsRepo,
		UserRepo: userRepo, Signals: signals, Log: zap.NewNop(),
	})

	err := svc.UnbindDevice(context.Background(), deviceID, userID)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !deviceRepo.hardDeleteCalled {
		t.Fatalf("expected hard delete once reassign clears the pending device_id reference")
	}
	if deviceRepo.setOwnerCalled {
		t.Fatalf("hard-deleted device should not also get SetOwner(nil) called")
	}
}

func TestUnbindDevice_CascadesReleaseToItsSims(t *testing.T) {
	deviceID, userID := uuid.New(), uuid.New()
	simA, simB := uuid.New(), uuid.New()

	simStore := newFakeSimStoreForSync()
	simStore.sims[simA] = entity.Sim{ID: simA, DeviceID: &deviceID}
	simStore.sims[simB] = entity.Sim{ID: simB, DeviceID: &deviceID}

	deviceRepo := &fakeDeviceRepoForDelete{}
	smsRepo := &fakeUnbindSmsRepo{simHasAny: false}
	userRepo := &fakeUnbindStrategyRepo{strategy: "reassign"}
	signals := &spyPublisher{}
	svc := NewDeviceService(DeviceDeps{
		Tx: passTx{}, DeviceRepo: deviceRepo, SimRepo: simStore, SmsRepo: smsRepo,
		UserRepo: userRepo, Signals: signals, Log: zap.NewNop(),
	})

	err := svc.UnbindDevice(context.Background(), deviceID, userID)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(simStore.releasedCalledFor) != 2 {
		t.Fatalf("expected both sims on the device to be released, got %v", simStore.releasedCalledFor)
	}
}

type fakeSimRepoForRelease struct {
	SimRepository
	releaseResult    bool
	releaseCalledFor uuid.UUID
	deleteCalled     bool
}

func (f *fakeSimRepoForRelease) Release(ctx context.Context, id, expectedDeviceID uuid.UUID) (bool, error) {
	f.releaseCalledFor = id
	return f.releaseResult, nil
}
func (f *fakeSimRepoForRelease) Delete(ctx context.Context, id uuid.UUID) error {
	f.deleteCalled = true
	return nil
}

func TestReleaseSim_NoHistory_HardDeletes(t *testing.T) {
	simID, deviceID, userID := uuid.New(), uuid.New(), uuid.New()
	simRepo := &fakeSimRepoForRelease{releaseResult: true}
	simSmsRepo := &fakeUnbindSmsRepo{simHasAny: false}
	svc := NewDeviceService(DeviceDeps{SimRepo: simRepo, SmsRepo: simSmsRepo, Log: zap.NewNop()})

	err := svc.releaseSim(context.Background(), simID, deviceID, userID, "reassign")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if simSmsRepo.simStrategyCalledWith != "reassign" {
		t.Fatalf("expected strategy to be applied")
	}
	if !simRepo.deleteCalled {
		t.Fatalf("expected sim row to be hard-deleted when it has no sms history")
	}
}

func TestReleaseSim_WithHistory_RetainsAfterStrategy(t *testing.T) {
	simID, deviceID, userID := uuid.New(), uuid.New(), uuid.New()
	simRepo := &fakeSimRepoForRelease{releaseResult: true}
	simSmsRepo := &fakeUnbindSmsRepo{simHasAny: true}
	svc := NewDeviceService(DeviceDeps{SimRepo: simRepo, SmsRepo: simSmsRepo, Log: zap.NewNop()})

	err := svc.releaseSim(context.Background(), simID, deviceID, userID, "cancel")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if simSmsRepo.simStrategyCalledWith != "cancel" {
		t.Fatalf("expected cancel strategy to be applied")
	}
	if simRepo.deleteCalled {
		t.Fatalf("sim with sms history must not be hard-deleted")
	}
}

func TestReleaseSim_AlreadyMovedConcurrently_NoOp(t *testing.T) {
	simID, deviceID, userID := uuid.New(), uuid.New(), uuid.New()
	simRepo := &fakeSimRepoForRelease{releaseResult: false} // CAS проиграла — SIM уже переехала
	simSmsRepo := &fakeUnbindSmsRepo{}
	svc := NewDeviceService(DeviceDeps{SimRepo: simRepo, SmsRepo: simSmsRepo, Log: zap.NewNop()})

	err := svc.releaseSim(context.Background(), simID, deviceID, userID, "cancel")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if simSmsRepo.simStrategyCalledWith != "" {
		t.Fatalf("strategy must not be applied when release CAS lost the race")
	}
	if simRepo.deleteCalled {
		t.Fatalf("must not delete a sim that already moved to another device")
	}
}

// fakeSimStoreForSync — стейтфулный фейк SimRepository: хранит SIM в памяти и ведёт себя
// как настоящая БД (Upsert/Release реально меняют device_id), иначе claim/reject/move/
// release-дифф просто нечего было бы проверять.
type fakeSimStoreForSync struct {
	sims              map[uuid.UUID]entity.Sim
	byPhone           map[string]uuid.UUID
	releasedCalledFor []uuid.UUID
	deletedCalledFor  []uuid.UUID
}

func newFakeSimStoreForSync() *fakeSimStoreForSync {
	return &fakeSimStoreForSync{sims: map[uuid.UUID]entity.Sim{}, byPhone: map[string]uuid.UUID{}}
}

func (f *fakeSimStoreForSync) GetByDeviceID(ctx context.Context, deviceID uuid.UUID) ([]entity.Sim, error) {
	var result []entity.Sim
	for _, s := range f.sims {
		if s.DeviceID != nil && *s.DeviceID == deviceID {
			result = append(result, s)
		}
	}
	return result, nil
}

func (f *fakeSimStoreForSync) GetByPhoneNumber(ctx context.Context, phoneNumber string) (entity.Sim, error) {
	id, ok := f.byPhone[phoneNumber]
	if !ok {
		return entity.Sim{}, apperr.ErrNotFound
	}
	return f.sims[id], nil
}

func (f *fakeSimStoreForSync) Upsert(ctx context.Context, deviceID uuid.UUID, slot int32, operator string, carrierID *int32, phoneNumber *string) (entity.Sim, error) {
	if phoneNumber != nil {
		if id, ok := f.byPhone[*phoneNumber]; ok {
			s := f.sims[id]
			s.DeviceID = &deviceID
			f.sims[id] = s
			return s, nil
		}
		id := uuid.New()
		s := entity.Sim{ID: id, DeviceID: &deviceID, PhoneNumber: phoneNumber}
		f.sims[id] = s
		f.byPhone[*phoneNumber] = id
		return s, nil
	}
	id := uuid.New()
	s := entity.Sim{ID: id, DeviceID: &deviceID}
	f.sims[id] = s
	return s, nil
}

func (f *fakeSimStoreForSync) Release(ctx context.Context, id, expectedDeviceID uuid.UUID) (bool, error) {
	f.releasedCalledFor = append(f.releasedCalledFor, id)
	s, ok := f.sims[id]
	if !ok || s.DeviceID == nil || *s.DeviceID != expectedDeviceID {
		return false, nil
	}
	s.DeviceID = nil
	f.sims[id] = s
	return true, nil
}

func (f *fakeSimStoreForSync) Delete(ctx context.Context, id uuid.UUID) error {
	f.deletedCalledFor = append(f.deletedCalledFor, id)
	delete(f.sims, id)
	return nil
}

type fakeDeviceRepoForSync struct {
	DeviceRepository
	owners map[uuid.UUID]*uuid.UUID
}

func (f *fakeDeviceRepoForSync) FindUserIDByDeviceID(ctx context.Context, deviceID uuid.UUID) (*uuid.UUID, error) {
	return f.owners[deviceID], nil
}

func TestSyncSims_ClaimsOrphanedSimByPhoneNumber(t *testing.T) {
	deviceID, userID := uuid.New(), uuid.New()
	phone := "+79990000000"
	orphanID := uuid.New()

	store := newFakeSimStoreForSync()
	store.sims[orphanID] = entity.Sim{ID: orphanID, PhoneNumber: &phone}
	store.byPhone[phone] = orphanID

	deviceRepo := &fakeDeviceRepoForSync{owners: map[uuid.UUID]*uuid.UUID{}}
	userRepo := &fakeUnbindStrategyRepo{strategy: "reassign"}
	svc := NewDeviceService(DeviceDeps{
		Tx: passTx{}, DeviceRepo: deviceRepo, SimRepo: store, SmsRepo: &fakeUnbindSmsRepo{},
		UserRepo: userRepo, Log: zap.NewNop(),
	})

	_, err := svc.syncSims(context.Background(), deviceID, userID, []entity.SimInfo{{Slot: 0, PhoneNumber: &phone}})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if store.sims[orphanID].DeviceID == nil || *store.sims[orphanID].DeviceID != deviceID {
		t.Fatalf("expected orphaned sim to be claimed by device %s", deviceID)
	}
}

// Триггер 6b (docs/sms-dispatch-design.md §5): SIM, которой не было на устройстве в
// прошлом heartbeat-цикле (before пуст), успешно claim-ится → syncSims обязан спросить
// FindStaleSimAnchorOwners и вернуть её результат наружу.
func TestSyncSims_NewlyArrivedSimTriggersStaleOwnerLookup(t *testing.T) {
	deviceID, userID := uuid.New(), uuid.New()
	phone := "+79990000000"
	simID := uuid.New()

	store := newFakeSimStoreForSync()
	store.sims[simID] = entity.Sim{ID: simID, PhoneNumber: &phone} // DeviceID == nil — была в подвесе
	store.byPhone[phone] = simID

	deviceRepo := &fakeDeviceRepoForSync{owners: map[uuid.UUID]*uuid.UUID{}}
	userRepo := &fakeUnbindStrategyRepo{strategy: "reassign"}
	staleOwner := uuid.New()
	svc := NewDeviceService(DeviceDeps{
		Tx: passTx{}, DeviceRepo: deviceRepo, SimRepo: store, UserRepo: userRepo, Log: zap.NewNop(),
		SmsRepo: &fakeUnbindSmsRepo{staleSimAnchorOwners: []uuid.UUID{staleOwner}},
	})

	staleOwners, err := svc.syncSims(context.Background(), deviceID, userID, []entity.SimInfo{{Slot: 0, PhoneNumber: &phone}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(staleOwners) != 1 || staleOwners[0] != staleOwner {
		t.Fatalf("expected [%s], got %v", staleOwner, staleOwners)
	}
}

// Симметрично: SIM, которая уже стояла на этом устройстве прошлый цикл (входит в before),
// не должна повторно будить чужой аккаунт на каждом heartbeat — иначе один и тот же
// зависший якорь бесконечно дёргал бы диспетчер вместо однократного срабатывания.
func TestSyncSims_AlreadyPresentSimSkipsStaleOwnerLookup(t *testing.T) {
	deviceID, userID := uuid.New(), uuid.New()
	phone := "+79990000000"
	simID := uuid.New()

	store := newFakeSimStoreForSync()
	store.sims[simID] = entity.Sim{ID: simID, DeviceID: &deviceID, PhoneNumber: &phone} // уже стояла здесь
	store.byPhone[phone] = simID

	deviceRepo := &fakeDeviceRepoForSync{owners: map[uuid.UUID]*uuid.UUID{}}
	userRepo := &fakeUnbindStrategyRepo{strategy: "reassign"}
	svc := NewDeviceService(DeviceDeps{
		Tx: passTx{}, DeviceRepo: deviceRepo, SimRepo: store, UserRepo: userRepo, Log: zap.NewNop(),
		// сработай запрос — тест бы это увидел, поэтому непустой staleSimAnchorOwners тут ловушка
		SmsRepo: &fakeUnbindSmsRepo{staleSimAnchorOwners: []uuid.UUID{uuid.New()}},
	})

	staleOwners, err := svc.syncSims(context.Background(), deviceID, userID, []entity.SimInfo{{Slot: 0, PhoneNumber: &phone}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(staleOwners) != 0 {
		t.Fatalf("sim already on this device must not re-trigger 6b, got %v", staleOwners)
	}
}

func TestSyncSims_RejectsForeignAccountSim(t *testing.T) {
	deviceID, otherDeviceID := uuid.New(), uuid.New()
	userID, foreignUserID := uuid.New(), uuid.New()
	phone := "+79990000000"
	simID := uuid.New()

	store := newFakeSimStoreForSync()
	store.sims[simID] = entity.Sim{ID: simID, DeviceID: &otherDeviceID, PhoneNumber: &phone}
	store.byPhone[phone] = simID

	deviceRepo := &fakeDeviceRepoForSync{owners: map[uuid.UUID]*uuid.UUID{otherDeviceID: &foreignUserID}}
	userRepo := &fakeUnbindStrategyRepo{strategy: "reassign"}
	svc := NewDeviceService(DeviceDeps{
		Tx: passTx{}, DeviceRepo: deviceRepo, SimRepo: store, SmsRepo: &fakeUnbindSmsRepo{},
		UserRepo: userRepo, Log: zap.NewNop(),
	})

	_, err := svc.syncSims(context.Background(), deviceID, userID, []entity.SimInfo{{Slot: 0, PhoneNumber: &phone}})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if store.sims[simID].DeviceID == nil || *store.sims[simID].DeviceID != otherDeviceID {
		t.Fatalf("foreign-owned sim must stay on its original device, got %v", store.sims[simID].DeviceID)
	}
}

func TestSyncSims_MovesSimWithinSameAccount(t *testing.T) {
	deviceID, otherDeviceID := uuid.New(), uuid.New()
	userID := uuid.New()
	phone := "+79990000000"
	simID := uuid.New()

	store := newFakeSimStoreForSync()
	store.sims[simID] = entity.Sim{ID: simID, DeviceID: &otherDeviceID, PhoneNumber: &phone}
	store.byPhone[phone] = simID

	deviceRepo := &fakeDeviceRepoForSync{owners: map[uuid.UUID]*uuid.UUID{otherDeviceID: &userID}}
	userRepo := &fakeUnbindStrategyRepo{strategy: "reassign"}
	svc := NewDeviceService(DeviceDeps{
		Tx: passTx{}, DeviceRepo: deviceRepo, SimRepo: store, SmsRepo: &fakeUnbindSmsRepo{},
		UserRepo: userRepo, Log: zap.NewNop(),
	})

	_, err := svc.syncSims(context.Background(), deviceID, userID, []entity.SimInfo{{Slot: 0, PhoneNumber: &phone}})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if store.sims[simID].DeviceID == nil || *store.sims[simID].DeviceID != deviceID {
		t.Fatalf("expected sim to move to device %s within the same account", deviceID)
	}
}

func TestSyncSims_ReleasesSimNoLongerReported(t *testing.T) {
	deviceID, userID := uuid.New(), uuid.New()
	goneSimID := uuid.New()
	slot := int32(1)

	store := newFakeSimStoreForSync()
	store.sims[goneSimID] = entity.Sim{ID: goneSimID, DeviceID: &deviceID, Slot: &slot}

	deviceRepo := &fakeDeviceRepoForSync{owners: map[uuid.UUID]*uuid.UUID{}}
	userRepo := &fakeUnbindStrategyRepo{strategy: "reassign"}
	simSmsRepo := &fakeUnbindSmsRepo{simHasAny: false}
	svc := NewDeviceService(DeviceDeps{
		Tx: passTx{}, DeviceRepo: deviceRepo, SimRepo: store, SmsRepo: simSmsRepo,
		UserRepo: userRepo, Log: zap.NewNop(),
	})

	// heartbeat приходит пустым — раньше на устройстве была SIM в слоте 1, теперь её нет
	_, err := svc.syncSims(context.Background(), deviceID, userID, []entity.SimInfo{})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(store.releasedCalledFor) != 1 || store.releasedCalledFor[0] != goneSimID {
		t.Fatalf("expected the missing sim to be released, got %v", store.releasedCalledFor)
	}
	if len(store.deletedCalledFor) != 1 {
		t.Fatalf("expected sim with no sms history to be hard-deleted after release")
	}
}

// --- Триггеры 4 и 5 (§5): решение о проходе принимает сервис, а не хендлер. ---

// before — состояние устройства ДО апдейта. Переходы (§5) считаются относительно него:
// после UpdateSettings прежнее значение уже недоступно, поэтому читать его обязан тот же
// метод, что и меняет.
func (f *fakeDeviceRepoUpdateSettings) FindByID(_ context.Context, _, _ uuid.UUID) (*entity.Device, error) {
	f.findCalled = true
	if f.before == nil {
		return &entity.Device{}, nil
	}
	return f.before, nil
}

func editWithBefore(t *testing.T, before *entity.Device, isActive *bool, capacity *int32) bool {
	t.Helper()
	repo := &fakeDeviceRepoUpdateSettings{before: before}
	svc := NewDeviceService(DeviceDeps{Tx: passTx{}, DeviceRepo: repo, Signals: &spyPublisher{}, Log: zap.NewNop()})
	dispatchNeeded, err := svc.EditDevice(context.Background(), uuid.New(), uuid.New(), isActive, nil, nil, capacity, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	return dispatchNeeded
}

// Триггер 4 — проход нужен на ПЕРЕХОДЕ false→true, а не на каждом PATCH с is_active:true.
// Повторное включение уже активного телефона мест в парке не прибавляет.
func TestEditDevice_DispatchNeededOnActivationOnly(t *testing.T) {
	on, off := true, false

	if !editWithBefore(t, &entity.Device{IsActive: false}, &on, nil) {
		t.Fatal("включение выключенного — в парке появился исполнитель, проход нужен")
	}
	if editWithBefore(t, &entity.Device{IsActive: true}, &on, nil) {
		t.Fatal("уже активен — перехода нет, проход не нужен")
	}
	if editWithBefore(t, &entity.Device{IsActive: true}, &off, nil) {
		t.Fatal("выключение — исполнителей стало меньше, проход не нужен")
	}
}

// Триггер 5 — только РОСТ ёмкости. Снижение и то же значение мест не прибавляют, и
// проход гарантированно ничего бы не выдал.
func TestEditDevice_DispatchNeededOnCapacityGrowthOnly(t *testing.T) {
	grow, shrink, same := int32(20), int32(10), int32(20)

	if !editWithBefore(t, &entity.Device{QueueCapacity: 10}, nil, &grow) {
		t.Fatal("рост ёмкости — мест прибавилось, проход нужен")
	}
	if editWithBefore(t, &entity.Device{QueueCapacity: 20}, nil, &shrink) {
		t.Fatal("снижение ёмкости — мест не прибавится, проход не нужен")
	}
	if editWithBefore(t, &entity.Device{QueueCapacity: 20}, nil, &same) {
		t.Fatal("то же значение — ничего не изменилось, проход не нужен")
	}
}

// Активация вместе с ростом ёмкости — это по-прежнему ОДИН повод для прохода, а не два:
// решение булево, и хендлеру незачем знать, какой из двух триггеров сработал.
func TestEditDevice_ActivationWithGrowthIsOneReason(t *testing.T) {
	on, grow := true, int32(15)
	if !editWithBefore(t, &entity.Device{IsActive: false, QueueCapacity: 5}, &on, &grow) {
		t.Fatal("оба перехода сразу — проход нужен")
	}
}

// Поля, не влияющие на места в парке, состояние ДО апдейта читать не заставляют: лишний
// SELECT на каждое переименование не нужен, а проход не нужен тем более.
func TestEditDevice_UnrelatedFieldsNeedNoDispatch(t *testing.T) {
	name := "новое имя"
	repo := &fakeDeviceRepoUpdateSettings{before: &entity.Device{IsActive: true, QueueCapacity: 30}}
	svc := NewDeviceService(DeviceDeps{Tx: passTx{}, DeviceRepo: repo, Notifier: &fakeConnectionNotifier{}, Signals: &spyPublisher{}, Log: zap.NewNop()})

	dispatchNeeded, err := svc.EditDevice(context.Background(), uuid.New(), uuid.New(), nil, nil, &name, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dispatchNeeded {
		t.Fatal("переименование мест в парке не меняет")
	}
	if repo.findCalled {
		t.Fatal("состояние ДО апдейта читать незачем: ни is_active, ни queue_capacity не менялись")
	}
}

func (r *fakeDeviceRepoUpdateSettings) LockForWebhook(context.Context, uuid.UUID) error { return nil }
func (r *fakeDeviceRepoUpdateSettings) FindWebhookInfo(_ context.Context, id uuid.UUID) (*entity.Device, error) {
	if r.before != nil {
		return whCopy(r.before), nil
	}
	return &entity.Device{ID: id}, nil
}
func (r *fakeDeviceRepoForDelete) LockForWebhook(context.Context, uuid.UUID) error { return nil }
func (r *fakeDeviceRepoForSync) LockForWebhook(context.Context, uuid.UUID) error   { return nil }
func (r *fakeDeviceRepoForSync) FindWebhookInfo(_ context.Context, id uuid.UUID) (*entity.Device, error) {
	return &entity.Device{ID: id, UserID: r.owners[id]}, nil
}
