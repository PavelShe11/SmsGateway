package service

import (
	"context"
	"testing"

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

func (f *fakeConnectionNotifier) SendConfig(deviceID uuid.UUID, panelURL, version string) {
	f.configCalledFor = deviceID
}
func (f *fakeConnectionNotifier) SendDeviceState(deviceID uuid.UUID, isActive bool) {
	f.deviceStateCalledFor = deviceID
}

func TestDeviceService_Connect_SetsOnlineAndPushesConfigAndState(t *testing.T) {
	deviceID := uuid.New()
	repo := &fakeDeviceRepoOnline{}
	notifier := &fakeConnectionNotifier{}
	svc := NewDeviceService(repo, nil, nil, nil, nil, notifier, zap.NewNop())

	device := &entity.Device{ID: deviceID, IsActive: true}
	if err := svc.Connect(context.Background(), device, "http://panel.local", "1.0.0"); err != nil {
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
