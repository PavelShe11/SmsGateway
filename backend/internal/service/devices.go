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
	UpdateHeartbeat(ctx context.Context, id uuid.UUID, battery int32, isCharging bool, simList []entity.SimInfo, agentVersion, androidVersion *string) error
	SetOnline(ctx context.Context, id uuid.UUID, isOnline bool) error
}

type BindingSessionRepository interface {
	Create(ctx context.Context, userID uuid.UUID, expiresAt time.Time) (*entity.DeviceBindingSession, error)
	FindByID(ctx context.Context, id uuid.UUID) (*entity.DeviceBindingSession, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

type SimRepository interface {
	Upsert(ctx context.Context, deviceID uuid.UUID, slot int32, operator string) (entity.Sim, error)
}

type DeviceSmsRepository interface {
	ResetProcessingForDevice(ctx context.Context, deviceID uuid.UUID) error
}

type DeviceDisconnector interface {
	Disconnect(deviceID uuid.UUID)
}

type DeviceService struct {
	deviceRepo     DeviceRepository
	bindingRepo    BindingSessionRepository
	simRepo        SimRepository
	smsRepo        DeviceSmsRepository
	hub            DeviceDisconnector
	log            *zap.Logger
}

func NewDeviceService(deviceRepo DeviceRepository, bindingRepo BindingSessionRepository, simRepo SimRepository, smsRepo DeviceSmsRepository, hub DeviceDisconnector, log *zap.Logger) *DeviceService {
	return &DeviceService{
		deviceRepo:  deviceRepo,
		bindingRepo: bindingRepo,
		simRepo:     simRepo,
		smsRepo:     smsRepo,
		hub:         hub,
		log:         log.Named("device-service"),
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
	if err := s.deviceRepo.Delete(ctx, id, userID); err != nil {
		return err
	}
	s.hub.Disconnect(id)
	return nil
}

// CreateBindingSession открывает сессию привязки устройства, действительную 10 минут.
func (s *DeviceService) CreateBindingSession(ctx context.Context, userID uuid.UUID) (*entity.DeviceBindingSession, error) {
	expiresAt := time.Now().Add(10 * time.Minute)
	return s.bindingRepo.Create(ctx, userID, expiresAt)
}

// BindDeviceByID валидирует сессию привязки по UUID, создаёт устройство и возвращает plaintext device_token.
func (s *DeviceService) BindDeviceByID(ctx context.Context, bindingID uuid.UUID, name string) (*entity.Device, string, error) {
	session, err := s.bindingRepo.FindByID(ctx, bindingID)
	if err != nil {
		return nil, "", apperr.ErrNotFound
	}
	if time.Now().After(session.ExpiresAt) {
		_ = s.bindingRepo.Delete(ctx, session.ID)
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

	device, err := s.deviceRepo.Create(ctx, session.UserID, name, tokenHash, shortID)
	if err != nil {
		return nil, "", err
	}

	_ = s.bindingRepo.Delete(ctx, session.ID)

	return device, plainToken, nil
}

// FindByToken аутентифицирует устройство по plaintext device_token.
func (s *DeviceService) FindByToken(ctx context.Context, token string) (*entity.Device, error) {
	hash := sha256.Sum256([]byte(token))
	tokenHash := hex.EncodeToString(hash[:])
	return s.deviceRepo.FindByTokenHash(ctx, tokenHash)
}

// UpdateHeartbeat обновляет статус устройства и upsert SIM-карты в таблицу sims.
func (s *DeviceService) UpdateHeartbeat(ctx context.Context, deviceID uuid.UUID, battery int32, isCharging bool, simList []entity.SimInfo, agentVersion, androidVersion *string) error {
	enriched := make([]entity.SimInfo, 0, len(simList))
	for _, sim := range simList {
		upserted, err := s.simRepo.Upsert(ctx, deviceID, int32(sim.Slot), sim.Operator)
		if err != nil {
			s.log.Warn("upsert sim failed", zap.Int("slot", sim.Slot), zap.Error(err))
			enriched = append(enriched, sim)
		} else {
			enriched = append(enriched, entity.SimInfo{ID: upserted.ID.String(), Slot: sim.Slot, Operator: sim.Operator})
		}
	}
	return s.deviceRepo.UpdateHeartbeat(ctx, deviceID, battery, isCharging, enriched, agentVersion, androidVersion)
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
