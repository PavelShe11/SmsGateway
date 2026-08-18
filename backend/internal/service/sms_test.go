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

type fakeSmsDeviceLocator struct {
	deviceIDs []uuid.UUID
}

func (f fakeSmsDeviceLocator) ConnectedDevicesForUser(uuid.UUID) []uuid.UUID {
	return f.deviceIDs
}

func TestSmsService_DispatchNextSmsForUser_NoConnectedDevices_NoOp(t *testing.T) {
	svc := NewSmsService(nil, fakeSmsDeviceLocator{}, nil, nil, nil, zap.NewNop())

	svc.DispatchNextSmsForUser(context.Background(), uuid.New())
}

type fakeTransport struct{}

func (f *fakeTransport) SendSmsTask(deviceID uuid.UUID, sms *entity.Sms) error { return nil }
func (f *fakeTransport) ConnectedDevicesForUser(userID uuid.UUID) []uuid.UUID {
	return nil
}

type fakeSmsRepoForDispatch struct {
	SmsRepository
	findPendingCalled bool
}

func (f *fakeSmsRepoForDispatch) FindPendingForDevice(ctx context.Context, userID, deviceID uuid.UUID) (*entity.Sms, error) {
	f.findPendingCalled = true
	return nil, nil
}

func TestDispatchNextSmsForDevice_SkipsWhenDeviceUnbound(t *testing.T) {
	smsRepo := &fakeSmsRepoForDispatch{}
	transport := &fakeTransport{}
	svc := NewSmsService(smsRepo, transport, transport, nil, nil, zap.NewNop())

	svc.DispatchNextSmsForDevice(context.Background(), &entity.Device{ID: uuid.New(), UserID: nil})

	if smsRepo.findPendingCalled {
		t.Fatalf("must not query pending sms for a device with no current owner")
	}
}

type fakeSmsRepoForUpdateTook struct {
	SmsRepository
	sms               *entity.Sms
	findPendingCalled bool
}

func (f *fakeSmsRepoForUpdateTook) FindByID(ctx context.Context, id, userID uuid.UUID) (*entity.Sms, error) {
	return f.sms, nil
}
func (f *fakeSmsRepoForUpdateTook) UpdateDeviceTook(ctx context.Context, smsID, deviceID uuid.UUID, simTookID *uuid.UUID, status entity.SmsStatus, errMsg *string) error {
	return nil
}
func (f *fakeSmsRepoForUpdateTook) FindPendingForDevice(ctx context.Context, userID, deviceID uuid.UUID) (*entity.Sms, error) {
	f.findPendingCalled = true
	return nil, nil
}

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
	svc := NewSmsService(&fakeSmsRepoForDispatch{}, nil, nil, simFinder, deviceLookup, zap.NewNop())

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
			_, err := svc.Send(context.Background(), userID, "hi", "+79990000000", tt.deviceID, tt.simID)
			if !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
		})
	}
}

// TestUpdateDeviceTook_DoesNotDispatchToUnboundDevice — регрессионный тест на гонку дублей:
// если устройство отвязали/переехало к другому аккаунту МЕЖДУ claim'ом SMS и этим PATCH,
// диспетчеризация следующей задачи не должна опираться на фиксированного владельца сессии
// (params.UserID), а обязана смотреть на РЕАЛЬНОГО текущего владельца через DeviceLookup.
func TestUpdateDeviceTook_DoesNotDispatchToUnboundDevice(t *testing.T) {
	deviceID := uuid.New()
	smsID := uuid.New()
	sessionUserID := uuid.New()

	smsRepo := &fakeSmsRepoForUpdateTook{sms: &entity.Sms{ID: smsID, Status: entity.SmsStatusProcessing}}
	deviceLookup := &fakeDeviceLookup{device: &entity.Device{ID: deviceID, UserID: nil}}
	transport := &fakeTransport{}
	svc := NewSmsService(smsRepo, transport, transport, nil, deviceLookup, zap.NewNop())

	err := svc.UpdateDeviceTook(context.Background(), UpdateDeviceTookParams{
		SmsID:    smsID,
		UserID:   sessionUserID,
		DeviceID: deviceID,
		Status:   entity.SmsStatusSent,
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if smsRepo.findPendingCalled {
		t.Fatalf("must not dispatch a new task to a device that is currently unbound (nil owner)")
	}
}
