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
	onlineValue      bool
}

func (f *fakeDeviceRepoOnline) SetOnline(ctx context.Context, id uuid.UUID, isOnline bool) error {
	f.onlineCalledWith = id
	f.onlineValue = isOnline
	return nil
}

type fakeConnectionNotifier struct {
	configCalledFor      uuid.UUID
	deviceStateCalledFor uuid.UUID
}

func (f *fakeConnectionNotifier) SendConfig(deviceID, userID uuid.UUID, panelURL, version string) {
	f.configCalledFor = deviceID
}
func (f *fakeConnectionNotifier) SendDeviceState(deviceID uuid.UUID, isActive bool) {
	f.deviceStateCalledFor = deviceID
}

func TestDeviceService_Connect_SetsOnlineAndPushesConfigAndState(t *testing.T) {
	deviceID := uuid.New()
	repo := &fakeDeviceRepoOnline{}
	notifier := &fakeConnectionNotifier{}
	svc := NewDeviceService(repo, nil, nil, nil, nil, nil, notifier, nil, nil, zap.NewNop())

	device := &entity.Device{ID: deviceID, IsActive: true}
	if err := svc.Connect(context.Background(), device, uuid.New(), "http://panel.local", "1.0.0"); err != nil {
		t.Fatalf("Connect failed: %v", err)
	}

	if repo.onlineCalledWith != deviceID || !repo.onlineValue {
		t.Fatalf("expected SetOnline(true) for %s", deviceID)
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
func (f *fakeSessionRepoForAuth) FindByDeviceAndUser(ctx context.Context, deviceID, userID uuid.UUID) (*entity.DeviceSession, error) {
	return nil, apperr.ErrNotFound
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
	svc := NewDeviceService(deviceRepo, nil, nil, nil, nil, nil, nil, sessionRepo, nil, zap.NewNop())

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
}

func (f *fakeBindingRepo) Create(ctx context.Context, userID uuid.UUID, expiresAt time.Time) (*entity.DeviceBindingSession, error) {
	return f.session, nil
}
func (f *fakeBindingRepo) FindByID(ctx context.Context, id uuid.UUID) (*entity.DeviceBindingSession, error) {
	return f.session, nil
}
func (f *fakeBindingRepo) Delete(ctx context.Context, id uuid.UUID) error { return nil }

type fakeDeviceRepoForBind struct {
	DeviceRepository
	byAndroidID  *entity.Device
	createCalled bool
	ownerSetTo   *uuid.UUID
}

func (f *fakeDeviceRepoForBind) FindByAndroidID(ctx context.Context, androidID string) (*entity.Device, error) {
	if f.byAndroidID == nil {
		return nil, apperr.ErrNotFound
	}
	return f.byAndroidID, nil
}
func (f *fakeDeviceRepoForBind) Create(ctx context.Context, userID uuid.UUID, name, shortID, androidID string) (*entity.Device, error) {
	f.createCalled = true
	return &entity.Device{ID: uuid.New(), AndroidID: &androidID}, nil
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
	svc := NewDeviceService(deviceRepo, bindingRepo, nil, nil, nil, nil, nil, sessionRepo, nil, zap.NewNop())

	device, token, err := svc.BindDeviceByID(context.Background(), bindingSession.ID, "My phone", "abc123")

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

func TestBindDeviceByID_ForeignOwner_Rejected(t *testing.T) {
	bindingUserID := uuid.New()
	foreignUserID := uuid.New()
	androidID := "abc123"
	bindingSession := &entity.DeviceBindingSession{ID: uuid.New(), UserID: bindingUserID, ExpiresAt: time.Now().Add(time.Minute)}

	bindingRepo := &fakeBindingRepo{session: bindingSession}
	deviceRepo := &fakeDeviceRepoForBind{byAndroidID: &entity.Device{ID: uuid.New(), AndroidID: &androidID, UserID: &foreignUserID}}
	svc := NewDeviceService(deviceRepo, bindingRepo, nil, nil, nil, nil, nil, &fakeSessionRepoForBind{}, nil, zap.NewNop())

	_, _, err := svc.BindDeviceByID(context.Background(), bindingSession.ID, "My phone", androidID)

	if !errors.Is(err, apperr.ErrDeviceBoundToAnotherAccount) {
		t.Fatalf("expected ErrDeviceBoundToAnotherAccount, got %v", err)
	}
	if deviceRepo.createCalled {
		t.Fatalf("must not create a device row when android_id belongs to another account")
	}
	if deviceRepo.ownerSetTo != nil {
		t.Fatalf("must not touch ownership of a foreign-owned device")
	}
}

// fakeSmsRepoForDelete моделирует реальное поведение БД: hasTookHistory — устройство
// реально забирало SMS в работу (device_took_id, никакая стратегия это не трогает),
// hasPendingRef — ещё не забранная pending SMS, адресованная этому устройству через
// device_id. "reassign" зануляет device_id (снимает hasPendingRef), "cancel"/"hold" —
// намеренно нет (см. queries/sms.sql DeviceHasAnySms).
type fakeSmsRepoForDelete struct {
	hasTookHistory     bool
	hasPendingRef      bool
	strategyCalledWith string
	cancelCalledFor    uuid.UUID
}

func (f *fakeSmsRepoForDelete) DeviceHasAnySms(ctx context.Context, deviceID uuid.UUID) (bool, error) {
	return f.hasTookHistory || f.hasPendingRef, nil
}
func (f *fakeSmsRepoForDelete) ApplyUnbindStrategy(ctx context.Context, deviceID, userID uuid.UUID, strategy string) error {
	f.strategyCalledWith = strategy
	switch strategy {
	case "cancel":
		f.cancelCalledFor = deviceID
	case "reassign":
		f.hasPendingRef = false
	}
	return nil
}

type fakeDeviceRepoForDelete struct {
	DeviceRepository
	hardDeleteCalled bool
	setOwnerCalled   bool
	ownerSetTo       *uuid.UUID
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

type fakeHub struct{ disconnectCalledFor uuid.UUID }

func (f *fakeHub) Kick(deviceID uuid.UUID) { f.disconnectCalledFor = deviceID }

func TestUnbindDevice_NoHistory_HardDeletes(t *testing.T) {
	deviceID := uuid.New()
	userID := uuid.New()
	smsRepo := &fakeSmsRepoForDelete{}
	deviceRepo := &fakeDeviceRepoForDelete{}
	simRepo := newFakeSimStoreForSync()
	simSmsRepo := &fakeSimSmsRepoForRelease{}
	userRepo := &fakeUnbindStrategyRepo{strategy: "reassign"}
	hub := &fakeHub{}
	svc := NewDeviceService(deviceRepo, nil, simRepo, smsRepo, simSmsRepo, hub, nil, nil, userRepo, zap.NewNop())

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
	smsRepo := &fakeSmsRepoForDelete{hasTookHistory: true}
	deviceRepo := &fakeDeviceRepoForDelete{}
	simRepo := newFakeSimStoreForSync()
	simSmsRepo := &fakeSimSmsRepoForRelease{}
	userRepo := &fakeUnbindStrategyRepo{strategy: "cancel"}
	hub := &fakeHub{}
	svc := NewDeviceService(deviceRepo, nil, simRepo, smsRepo, simSmsRepo, hub, nil, nil, userRepo, zap.NewNop())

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
	smsRepo := &fakeSmsRepoForDelete{hasPendingRef: true}
	deviceRepo := &fakeDeviceRepoForDelete{}
	simRepo := newFakeSimStoreForSync()
	simSmsRepo := &fakeSimSmsRepoForRelease{}
	userRepo := &fakeUnbindStrategyRepo{strategy: "cancel"}
	hub := &fakeHub{}
	svc := NewDeviceService(deviceRepo, nil, simRepo, smsRepo, simSmsRepo, hub, nil, nil, userRepo, zap.NewNop())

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
	smsRepo := &fakeSmsRepoForDelete{hasPendingRef: true}
	deviceRepo := &fakeDeviceRepoForDelete{}
	simRepo := newFakeSimStoreForSync()
	simSmsRepo := &fakeSimSmsRepoForRelease{}
	userRepo := &fakeUnbindStrategyRepo{strategy: "reassign"}
	hub := &fakeHub{}
	svc := NewDeviceService(deviceRepo, nil, simRepo, smsRepo, simSmsRepo, hub, nil, nil, userRepo, zap.NewNop())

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
	smsRepo := &fakeSmsRepoForDelete{}
	simSmsRepo := &fakeSimSmsRepoForRelease{hasAny: false}
	userRepo := &fakeUnbindStrategyRepo{strategy: "reassign"}
	hub := &fakeHub{}
	svc := NewDeviceService(deviceRepo, nil, simStore, smsRepo, simSmsRepo, hub, nil, nil, userRepo, zap.NewNop())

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

type fakeSimSmsRepoForRelease struct {
	hasAny             bool
	strategyCalledWith string
}

func (f *fakeSimSmsRepoForRelease) SimHasAnySms(ctx context.Context, simID uuid.UUID) (bool, error) {
	return f.hasAny, nil
}
func (f *fakeSimSmsRepoForRelease) ApplySimUnbindStrategy(ctx context.Context, simID, userID uuid.UUID, strategy string) error {
	f.strategyCalledWith = strategy
	return nil
}

func TestReleaseSim_NoHistory_HardDeletes(t *testing.T) {
	simID, deviceID, userID := uuid.New(), uuid.New(), uuid.New()
	simRepo := &fakeSimRepoForRelease{releaseResult: true}
	simSmsRepo := &fakeSimSmsRepoForRelease{hasAny: false}
	svc := NewDeviceService(nil, nil, simRepo, nil, simSmsRepo, nil, nil, nil, nil, zap.NewNop())

	err := svc.releaseSim(context.Background(), simID, deviceID, userID, "reassign")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if simSmsRepo.strategyCalledWith != "reassign" {
		t.Fatalf("expected strategy to be applied")
	}
	if !simRepo.deleteCalled {
		t.Fatalf("expected sim row to be hard-deleted when it has no sms history")
	}
}

func TestReleaseSim_WithHistory_RetainsAfterStrategy(t *testing.T) {
	simID, deviceID, userID := uuid.New(), uuid.New(), uuid.New()
	simRepo := &fakeSimRepoForRelease{releaseResult: true}
	simSmsRepo := &fakeSimSmsRepoForRelease{hasAny: true}
	svc := NewDeviceService(nil, nil, simRepo, nil, simSmsRepo, nil, nil, nil, nil, zap.NewNop())

	err := svc.releaseSim(context.Background(), simID, deviceID, userID, "cancel")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if simSmsRepo.strategyCalledWith != "cancel" {
		t.Fatalf("expected cancel strategy to be applied")
	}
	if simRepo.deleteCalled {
		t.Fatalf("sim with sms history must not be hard-deleted")
	}
}

func TestReleaseSim_AlreadyMovedConcurrently_NoOp(t *testing.T) {
	simID, deviceID, userID := uuid.New(), uuid.New(), uuid.New()
	simRepo := &fakeSimRepoForRelease{releaseResult: false} // CAS проиграла — SIM уже переехала
	simSmsRepo := &fakeSimSmsRepoForRelease{}
	svc := NewDeviceService(nil, nil, simRepo, nil, simSmsRepo, nil, nil, nil, nil, zap.NewNop())

	err := svc.releaseSim(context.Background(), simID, deviceID, userID, "cancel")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if simSmsRepo.strategyCalledWith != "" {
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
	svc := NewDeviceService(deviceRepo, nil, store, nil, &fakeSimSmsRepoForRelease{}, nil, nil, nil, userRepo, zap.NewNop())

	err := svc.syncSims(context.Background(), deviceID, userID, []entity.SimInfo{{Slot: 0, PhoneNumber: &phone}})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if store.sims[orphanID].DeviceID == nil || *store.sims[orphanID].DeviceID != deviceID {
		t.Fatalf("expected orphaned sim to be claimed by device %s", deviceID)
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
	svc := NewDeviceService(deviceRepo, nil, store, nil, &fakeSimSmsRepoForRelease{}, nil, nil, nil, userRepo, zap.NewNop())

	err := svc.syncSims(context.Background(), deviceID, userID, []entity.SimInfo{{Slot: 0, PhoneNumber: &phone}})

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
	svc := NewDeviceService(deviceRepo, nil, store, nil, &fakeSimSmsRepoForRelease{}, nil, nil, nil, userRepo, zap.NewNop())

	err := svc.syncSims(context.Background(), deviceID, userID, []entity.SimInfo{{Slot: 0, PhoneNumber: &phone}})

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
	simSmsRepo := &fakeSimSmsRepoForRelease{hasAny: false}
	svc := NewDeviceService(deviceRepo, nil, store, nil, simSmsRepo, nil, nil, nil, userRepo, zap.NewNop())

	// heartbeat приходит пустым — раньше на устройстве была SIM в слоте 1, теперь её нет
	err := svc.syncSims(context.Background(), deviceID, userID, []entity.SimInfo{})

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
