package service

import (
	"context"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type ListSmsParams struct {
	UserID       uuid.UUID
	Page         int32
	PageSize     int32
	Search       string
	FilterStatus []string
	FilterPhone  string
	FilterDevice string
	DateFrom     *time.Time
	DateTo       *time.Time
	SortDesc     bool
}

type SmsRepository interface {
	Create(ctx context.Context, sms *entity.Sms) (*entity.Sms, error)
	FindByID(ctx context.Context, id, userID uuid.UUID) (*entity.Sms, error)
	UpdateStatus(ctx context.Context, id, userID uuid.UUID, status entity.SmsStatus) error
	Delete(ctx context.Context, id, userID uuid.UUID) error
	List(ctx context.Context, params ListSmsParams) ([]*entity.Sms, int64, error)
	CountByStatus(ctx context.Context, userID uuid.UUID) (map[string]int64, error)
	FindPendingForDevice(ctx context.Context, userID, deviceID uuid.UUID) (*entity.Sms, error)
	UpdateDeviceTook(ctx context.Context, smsID, deviceID uuid.UUID, status entity.SmsStatus) error
	CreateIncoming(ctx context.Context, userID, deviceID uuid.UUID, phone, message string) (*entity.Sms, error)
}

type SmsService struct {
	smsRepo SmsRepository
	log     *zap.Logger
}

func NewSmsService(smsRepo SmsRepository, log *zap.Logger) *SmsService {
	return &SmsService{smsRepo: smsRepo, log: log.Named("sms-service")}
}

// Send создаёт новое исходящее SMS со статусом pending.
func (s *SmsService) Send(ctx context.Context, userID uuid.UUID, message, phoneNumber string, deviceID *uuid.UUID, toSim *int32) (uuid.UUID, error) {
	sms := &entity.Sms{
		UserID:      userID,
		Message:     message,
		PhoneNumber: phoneNumber,
		Direction:   entity.SmsDirectionOutgoing,
		Status:      entity.SmsStatusPending,
		DeviceID:    deviceID,
		ToSim:       toSim,
	}
	created, err := s.smsRepo.Create(ctx, sms)
	if err != nil {
		s.log.Error("failed to create sms", zap.Error(err))
		return uuid.Nil, err
	}
	return created.ID, nil
}

// GetByID возвращает SMS по ID (с проверкой принадлежности пользователю).
func (s *SmsService) GetByID(ctx context.Context, id, userID uuid.UUID) (*entity.Sms, error) {
	sms, err := s.smsRepo.FindByID(ctx, id, userID)
	if err != nil {
		return nil, err
	}
	return sms, nil
}

// UpdateStatus обновляет статус SMS.
func (s *SmsService) UpdateStatus(ctx context.Context, id, userID uuid.UUID, status string) error {
	smsStatus := entity.SmsStatus(status)
	switch smsStatus {
	case entity.SmsStatusPending,
		entity.SmsStatusProcessing,
		entity.SmsStatusSent,
		entity.SmsStatusSendError,
		entity.SmsStatusDelivered,
		entity.SmsStatusDeliveryError:
		// valid
	default:
		return apperr.ErrInvalidSmsStatus
	}
	return s.smsRepo.UpdateStatus(ctx, id, userID, smsStatus)
}

// Delete удаляет SMS.
func (s *SmsService) Delete(ctx context.Context, id, userID uuid.UUID) error {
	return s.smsRepo.Delete(ctx, id, userID)
}

// List возвращает список SMS с пагинацией.
func (s *SmsService) List(ctx context.Context, params ListSmsParams) ([]*entity.Sms, int64, error) {
	if params.Page < 1 {
		params.Page = 1
	}
	if params.PageSize < 1 {
		params.PageSize = 20
	}
	return s.smsRepo.List(ctx, params)
}

// CountByStatus возвращает счётчики SMS по статусам.
func (s *SmsService) CountByStatus(ctx context.Context, userID uuid.UUID) (map[string]int64, error) {
	return s.smsRepo.CountByStatus(ctx, userID)
}

// FindPendingForDevice возвращает первый pending исходящий SMS для устройства.
func (s *SmsService) FindPendingForDevice(ctx context.Context, userID, deviceID uuid.UUID) (*entity.Sms, error) {
	return s.smsRepo.FindPendingForDevice(ctx, userID, deviceID)
}

// UpdateDeviceTook обновляет device_took_id и статус SMS (без проверки user_id — вызывается сервером).
func (s *SmsService) UpdateDeviceTook(ctx context.Context, smsID, deviceID uuid.UUID, status entity.SmsStatus) error {
	return s.smsRepo.UpdateDeviceTook(ctx, smsID, deviceID, status)
}

// CreateIncoming создаёт запись входящего SMS.
func (s *SmsService) CreateIncoming(ctx context.Context, userID, deviceID uuid.UUID, phone, message string) (*entity.Sms, error) {
	return s.smsRepo.CreateIncoming(ctx, userID, deviceID, phone, message)
}
