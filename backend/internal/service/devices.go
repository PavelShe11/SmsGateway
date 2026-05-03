package service

import (
	"context"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type DeviceRepository interface {
	FindAllByUserID(ctx context.Context, userID uuid.UUID) ([]*entity.Device, error)
	FindByID(ctx context.Context, id, userID uuid.UUID) (*entity.Device, error)
	UpdateSettings(ctx context.Context, id, userID uuid.UUID, isActive *bool, toSim *int32, smsDelay *int32) error
	Delete(ctx context.Context, id, userID uuid.UUID) error
}

type DeviceService struct {
	deviceRepo DeviceRepository
	log        *zap.Logger
}

func NewDeviceService(deviceRepo DeviceRepository, log *zap.Logger) *DeviceService {
	return &DeviceService{deviceRepo: deviceRepo, log: log.Named("device-service")}
}

func (s *DeviceService) ListDevices(ctx context.Context, userID uuid.UUID) ([]*entity.Device, error) {
	return s.deviceRepo.FindAllByUserID(ctx, userID)
}

func (s *DeviceService) GetByID(ctx context.Context, id, userID uuid.UUID) (*entity.Device, error) {
	return s.deviceRepo.FindByID(ctx, id, userID)
}

func (s *DeviceService) EditDevice(ctx context.Context, id, userID uuid.UUID, isActive *bool, toSim *int32, smsDelay *int32) error {
	return s.deviceRepo.UpdateSettings(ctx, id, userID, isActive, toSim, smsDelay)
}

func (s *DeviceService) DeleteDevice(ctx context.Context, id, userID uuid.UUID) error {
	return s.deviceRepo.Delete(ctx, id, userID)
}
