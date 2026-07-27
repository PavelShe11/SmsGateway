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
	svc := NewSmsService(nil, fakeSmsDeviceLocator{}, nil, nil, zap.NewNop())

	svc.DispatchNextSmsForUser(context.Background(), uuid.New())
}
