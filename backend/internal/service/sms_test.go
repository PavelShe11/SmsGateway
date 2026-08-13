package service

import (
	"context"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type fakeSmsDeviceLocator struct {
	devices []*entity.Device
}

func (f fakeSmsDeviceLocator) ConnectedDevicesForUser(uuid.UUID) []*entity.Device {
	return f.devices
}

func TestSmsService_DispatchNextSmsForUser_NoConnectedDevices_NoOp(t *testing.T) {
	svc := NewSmsService(nil, fakeSmsDeviceLocator{}, nil, nil, nil, zap.NewNop())

	svc.DispatchNextSmsForUser(context.Background(), uuid.New())
}

type fakeTransport struct{}

func (f *fakeTransport) SendSmsTask(deviceID uuid.UUID, sms *entity.Sms) error { return nil }
func (f *fakeTransport) ConnectedDevicesForUser(userID uuid.UUID) []*entity.Device {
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
}

func (f *fakeDeviceLookup) FindByIDRaw(ctx context.Context, id uuid.UUID) (*entity.Device, error) {
	return f.device, nil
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
