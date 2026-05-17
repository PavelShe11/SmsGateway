package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type DeviceRepository interface {
	FindAllByUserID(ctx context.Context, userID uuid.UUID) ([]*entity.Device, error)
	FindByID(ctx context.Context, id, userID uuid.UUID) (*entity.Device, error)
	UpdateSettings(ctx context.Context, id, userID uuid.UUID, isActive *bool, toSim *int32, smsDelay *int32, name *string) error
	Delete(ctx context.Context, id, userID uuid.UUID) error
	Create(ctx context.Context, userID uuid.UUID, name, tokenHash, shortID string) (*entity.Device, error)
	FindByTokenHash(ctx context.Context, tokenHash string) (*entity.Device, error)
	UpdateHeartbeat(ctx context.Context, id uuid.UUID, battery int32, isCharging bool, simList []entity.SimInfo) error
	SetOnline(ctx context.Context, id uuid.UUID, isOnline bool) error
}

type BindingCodeRepository interface {
	Create(ctx context.Context, userID uuid.UUID, code string, expiresAt time.Time) (*entity.DeviceBindingCode, error)
	FindByCode(ctx context.Context, code string) (*entity.DeviceBindingCode, error)
	FindByID(ctx context.Context, id uuid.UUID) (*entity.DeviceBindingCode, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

type SimRepository interface {
	Upsert(ctx context.Context, deviceID uuid.UUID, slot int32, operator string) (entity.Sim, error)
}

type DeviceSmsRepository interface {
	ResetProcessingForDevice(ctx context.Context, deviceID uuid.UUID) error
}

type DeviceService struct {
	deviceRepo      DeviceRepository
	bindingCodeRepo BindingCodeRepository
	simRepo         SimRepository
	smsRepo         DeviceSmsRepository
	log             *zap.Logger
}

func NewDeviceService(deviceRepo DeviceRepository, bindingCodeRepo BindingCodeRepository, simRepo SimRepository, smsRepo DeviceSmsRepository, log *zap.Logger) *DeviceService {
	return &DeviceService{
		deviceRepo:      deviceRepo,
		bindingCodeRepo: bindingCodeRepo,
		simRepo:         simRepo,
		smsRepo:         smsRepo,
		log:             log.Named("device-service"),
	}
}

func (s *DeviceService) ListDevices(ctx context.Context, userID uuid.UUID) ([]*entity.Device, error) {
	return s.deviceRepo.FindAllByUserID(ctx, userID)
}

func (s *DeviceService) GetByID(ctx context.Context, id, userID uuid.UUID) (*entity.Device, error) {
	return s.deviceRepo.FindByID(ctx, id, userID)
}

func (s *DeviceService) EditDevice(ctx context.Context, id, userID uuid.UUID, isActive *bool, toSim *int32, smsDelay *int32, name *string) error {
	return s.deviceRepo.UpdateSettings(ctx, id, userID, isActive, toSim, smsDelay, name)
}

func (s *DeviceService) DeleteDevice(ctx context.Context, id, userID uuid.UUID) error {
	if err := s.smsRepo.ResetProcessingForDevice(ctx, id); err != nil {
		s.log.Error("reset processing sms failed", zap.String("device_id", id.String()), zap.Error(err))
		return err
	}
	return s.deviceRepo.Delete(ctx, id, userID)
}

// GenerateBindingCode генерирует 8-символьный код привязки (A-Z0-9), действует 10 минут.
func (s *DeviceService) GenerateBindingCode(ctx context.Context, userID uuid.UUID) (*entity.DeviceBindingCode, error) {
	const charset = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	const length = 8
	b := make([]byte, length)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	code := make([]byte, length)
	for i := range b {
		code[i] = charset[int(b[i])%len(charset)]
	}
	expiresAt := time.Now().Add(10 * time.Minute)
	return s.bindingCodeRepo.Create(ctx, userID, string(code), expiresAt)
}

// BindDeviceByID валидирует код по UUID, создаёт устройство с указанным именем, возвращает plaintext device_token.
func (s *DeviceService) BindDeviceByID(ctx context.Context, bindingID uuid.UUID, name string) (*entity.Device, string, error) {
	binding, err := s.bindingCodeRepo.FindByID(ctx, bindingID)
	if err != nil {
		return nil, "", apperr.ErrNotFound
	}
	if time.Now().After(binding.ExpiresAt) {
		_ = s.bindingCodeRepo.Delete(ctx, binding.ID)
		return nil, "", apperr.ErrNotFound
	}

	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return nil, "", err
	}
	plainToken := hex.EncodeToString(tokenBytes)

	hash := sha256.Sum256([]byte(plainToken))
	tokenHash := hex.EncodeToString(hash[:])

	shortID, err := generateShortID()
	if err != nil {
		return nil, "", err
	}

	device, err := s.deviceRepo.Create(ctx, binding.UserID, name, tokenHash, shortID)
	if err != nil {
		return nil, "", err
	}

	_ = s.bindingCodeRepo.Delete(ctx, binding.ID)

	return device, plainToken, nil
}

// FindByToken аутентифицирует устройство по plaintext device_token.
func (s *DeviceService) FindByToken(ctx context.Context, token string) (*entity.Device, error) {
	hash := sha256.Sum256([]byte(token))
	tokenHash := hex.EncodeToString(hash[:])
	return s.deviceRepo.FindByTokenHash(ctx, tokenHash)
}

// UpdateHeartbeat обновляет статус устройства и upsert SIM-карты в таблицу sims.
func (s *DeviceService) UpdateHeartbeat(ctx context.Context, deviceID uuid.UUID, battery int32, isCharging bool, simList []entity.SimInfo) error {
	if err := s.deviceRepo.UpdateHeartbeat(ctx, deviceID, battery, isCharging, simList); err != nil {
		return err
	}
	for _, sim := range simList {
		if _, err := s.simRepo.Upsert(ctx, deviceID, int32(sim.Slot), sim.Operator); err != nil {
			s.log.Warn("upsert sim failed", zap.Int("slot", sim.Slot), zap.Error(err))
		}
	}
	return nil
}

// SetOnline обновляет статус онлайн.
func (s *DeviceService) SetOnline(ctx context.Context, deviceID uuid.UUID, isOnline bool) error {
	return s.deviceRepo.SetOnline(ctx, deviceID, isOnline)
}

const shortIDCharset = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghjkmnpqrstuvwxyz23456789"

func generateShortID() (string, error) {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	result := make([]byte, 6)
	for i := range b {
		result[i] = shortIDCharset[int(b[i])%len(shortIDCharset)]
	}
	return string(result), nil
}
