package service

import (
	"context"
	"errors"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type IncomingItem struct {
	Phone   string
	Message string
	SimID   *uuid.UUID
}

type UpdateDeviceTookParams struct {
	SmsID    uuid.UUID
	UserID   uuid.UUID
	DeviceID uuid.UUID
	SimSlot  *int32
	SimID    *string
	Status   entity.SmsStatus
	Error    *string
}

type ListSmsParams struct {
	UserID                   uuid.UUID
	Page                     int32
	PageSize                 int32
	Search                   string
	FilterStatus             []string
	FilterDirection          string
	FilterCorrespondentPhone string
	FilterDevice             string
	DateFrom                 *time.Time
	DateTo                   *time.Time
	SortDesc                 bool
}

// SmsDeviceLocator — часть WsHub, нужная сервису для поиска ID подключённых
// устройств пользователя. Актуальное состояние устройства хаб не хранит —
// за ним сервис идёт в DeviceLookup.
type SmsDeviceLocator interface {
	ConnectedDevicesForUser(userID uuid.UUID) []uuid.UUID
}

// SmsSender — часть sender.Ws, нужная сервису для отправки задачи на SMS.
type SmsSender interface {
	SendSmsTask(deviceID uuid.UUID, sms *entity.Sms) error
}

type SimFinder interface {
	GetByDeviceAndSlot(ctx context.Context, deviceID uuid.UUID, slot int32) (entity.Sim, error)
	GetByID(ctx context.Context, id uuid.UUID) (entity.Sim, error)
}

// DeviceLookup — доступ к реальному текущему состоянию устройства (nullable-владелец),
// нужен UpdateDeviceTook, чтобы диспетчеризовать следующую SMS с учётом ТЕКУЩЕГО, а не
// зафиксированного на момент выпуска токена, владельца устройства.
type DeviceLookup interface {
	FindByIDRaw(ctx context.Context, id uuid.UUID) (*entity.Device, error)
	FindUserIDByDeviceID(ctx context.Context, deviceID uuid.UUID) (*uuid.UUID, error)
}

type SmsRepository interface {
	Create(ctx context.Context, sms *entity.Sms) (*entity.Sms, error)
	FindByID(ctx context.Context, id, userID uuid.UUID) (*entity.Sms, error)
	UpdateStatus(ctx context.Context, id, userID uuid.UUID, status entity.SmsStatus, errMsg *string) error
	Delete(ctx context.Context, id, userID uuid.UUID) error
	List(ctx context.Context, params ListSmsParams) ([]*entity.Sms, int64, error)
	CountByStatus(ctx context.Context, userID uuid.UUID) (map[string]int64, error)
	FindPendingForDevice(ctx context.Context, userID, deviceID uuid.UUID) (*entity.Sms, error)
	ClaimForDevice(ctx context.Context, smsID, deviceID uuid.UUID) (bool, error)
	UpdateDeviceTook(ctx context.Context, smsID, deviceID uuid.UUID, simTookID *uuid.UUID, status entity.SmsStatus, errMsg *string) error
	CreateIncoming(ctx context.Context, userID, deviceID uuid.UUID, simID *uuid.UUID, phone, message string) (*entity.Sms, error)
	CreateIncomingBatch(ctx context.Context, userID, deviceID uuid.UUID, items []IncomingItem) error
}

type SmsService struct {
	smsRepo      SmsRepository
	hub          SmsDeviceLocator
	sender       SmsSender
	simFinder    SimFinder
	deviceLookup DeviceLookup
	log          *zap.Logger
}

func NewSmsService(smsRepo SmsRepository, hub SmsDeviceLocator, sender SmsSender, simFinder SimFinder, deviceLookup DeviceLookup, log *zap.Logger) *SmsService {
	return &SmsService{smsRepo: smsRepo, hub: hub, sender: sender, simFinder: simFinder, deviceLookup: deviceLookup, log: log.Named("sms-service")}
}

// Send создаёт новое исходящее SMS со статусом pending.
func (s *SmsService) Send(ctx context.Context, userID uuid.UUID, message, correspondentPhoneNumber string, deviceID *uuid.UUID, simID *uuid.UUID) (uuid.UUID, error) {
	if err := s.validateSendTarget(ctx, userID, deviceID, simID); err != nil {
		return uuid.Nil, err
	}

	sms := &entity.Sms{
		UserID:                   userID,
		Message:                  message,
		CorrespondentPhoneNumber: correspondentPhoneNumber,
		Direction:                entity.SmsDirectionOutgoing,
		Status:                   entity.SmsStatusPending,
		DeviceID:                 deviceID,
		SimID:                    simID,
	}
	created, err := s.smsRepo.Create(ctx, sms)
	if err != nil {
		s.log.Error("failed to create sms", zap.Error(err))
		return uuid.Nil, err
	}

	if s.hub != nil {
		s.DispatchNextSmsForUser(ctx, userID)
	}

	return created.ID, nil
}

// validateSendTarget проверяет, что явно указанные устройство/SIM существуют и сейчас
// привязаны к этому аккаунту. Без проверки несуществующий ID падает FK-нарушением (500),
// а чужой — молча уезжает произвольному устройству отправителя (ветка "hold" в
// FindPendingSmsForDevice), т.е. SMS уходит не с того номера, что просил клиент.
func (s *SmsService) validateSendTarget(ctx context.Context, userID uuid.UUID, deviceID, simID *uuid.UUID) error {
	if deviceID != nil {
		owns, err := s.userOwnsDevice(ctx, userID, *deviceID)
		if err != nil {
			return err
		}
		if !owns {
			return apperr.ErrDeviceNotOwned
		}
	}
	if simID == nil {
		return nil
	}

	sim, err := s.simFinder.GetByID(ctx, *simID)
	if err != nil {
		if errors.Is(err, apperr.ErrNotFound) {
			return apperr.ErrSimNotOwned
		}
		return err
	}
	// Владение SIM транзитивно: sims.device_id -> devices.user_id (миграция 000016),
	// поэтому ничья SIM (device_id IS NULL) не принадлежит никому.
	if sim.DeviceID == nil {
		return apperr.ErrSimNotOwned
	}
	if deviceID != nil {
		if *sim.DeviceID != *deviceID {
			return apperr.ErrSimNotOnDevice
		}
		return nil // владение этим устройством уже проверено выше
	}
	owns, err := s.userOwnsDevice(ctx, userID, *sim.DeviceID)
	if err != nil {
		return err
	}
	if !owns {
		return apperr.ErrSimNotOwned
	}
	return nil
}

func (s *SmsService) userOwnsDevice(ctx context.Context, userID, deviceID uuid.UUID) (bool, error) {
	owner, err := s.deviceLookup.FindUserIDByDeviceID(ctx, deviceID)
	if err != nil {
		if errors.Is(err, apperr.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	return owner != nil && *owner == userID, nil
}

func (s *SmsService) DispatchNextSmsForUser(ctx context.Context, userID uuid.UUID) {
	if s.hub == nil {
		return
	}
	for _, deviceID := range s.hub.ConnectedDevicesForUser(userID) {
		device, err := s.deviceLookup.FindByIDRaw(ctx, deviceID)
		if err != nil {
			s.log.Warn("device lookup failed, skipping next-sms dispatch", zap.String("device_id", deviceID.String()), zap.Error(err))
			continue
		}
		s.DispatchNextSmsForDevice(ctx, device)
	}
}

func (s *SmsService) DispatchNextSmsForDevice(ctx context.Context, device *entity.Device) {
	if s.sender == nil {
		return
	}
	if device.UserID == nil {
		return // устройство отвязано — новых задач ему не даём, только дослать статус уже взятого
	}

	sms, err := s.smsRepo.FindPendingForDevice(ctx, *device.UserID, device.ID)
	if err != nil {
		s.log.Debug("no pending SMS for device", zap.String("device_id", device.ID.String()), zap.Error(err))
		return
	}

	claimed, err := s.smsRepo.ClaimForDevice(ctx, sms.ID, device.ID)
	if err != nil {
		s.log.Error("claim SMS failed", zap.String("sms_id", sms.ID.String()), zap.Error(err))
		return
	}
	if !claimed {
		s.log.Debug("sms claim rejected: already claimed by another device, or device/sim ownership changed since dispatch", zap.String("sms_id", sms.ID.String()))
		return
	}

	if err := s.sender.SendSmsTask(device.ID, sms); err != nil {
		// Отката нет намеренно: SMS остаётся заклеймленной за этим устройством и уедет
		// при следующем триггере (§5), как правило — при его реконнекте. Снять клейм
		// вправе только стратегия отвязки (§19).
		s.log.Warn("send task:send_sms failed, sms stays claimed for this device",
			zap.String("sms_id", sms.ID.String()),
			zap.String("device_id", device.ID.String()),
			zap.Error(err))
		return
	}

	s.log.Info("task:send_sms sent", zap.String("sms_id", sms.ID.String()), zap.String("device_id", device.ID.String()))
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
func (s *SmsService) UpdateStatus(ctx context.Context, id, userID uuid.UUID, status entity.SmsStatus, errMsg *string) error {
	currentSms, err := s.smsRepo.FindByID(ctx, id, userID)
	if err != nil {
		s.log.Error("failed to get sms for status check", zap.Error(err))
		return err
	}
	if currentSms.Status == status {
		return nil
	}
	if !entity.CanTransition(currentSms.Status, status) {
		return apperr.ErrInvalidSmsStatus
	}
	return s.smsRepo.UpdateStatus(ctx, id, userID, status, errMsg)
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

func (s *SmsService) UpdateDeviceTook(ctx context.Context, params UpdateDeviceTookParams) error {
	simTookID, err := s.resolveSimTookID(ctx, params.DeviceID, params.SimSlot, params.SimID)
	if err != nil {
		return err
	}

	currentSms, err := s.smsRepo.FindByID(ctx, params.SmsID, params.UserID)
	if err != nil {
		s.log.Error("failed to get sms for status check", zap.Error(err))
		return err
	}
	if currentSms.Status == params.Status {
		return nil
	}
	if !entity.CanTransition(currentSms.Status, params.Status) {
		return apperr.ErrInvalidSmsStatus
	}
	if err := s.smsRepo.UpdateDeviceTook(ctx, params.SmsID, params.DeviceID, simTookID, params.Status, params.Error); err != nil {
		return err
	}

	device, err := s.deviceLookup.FindByIDRaw(ctx, params.DeviceID)
	if err != nil {
		s.log.Warn("device lookup failed, skipping next-sms dispatch", zap.String("device_id", params.DeviceID.String()), zap.Error(err))
		return nil
	}
	s.DispatchNextSmsForDevice(ctx, device)
	return nil
}

func (s *SmsService) resolveSimTookID(ctx context.Context, deviceID uuid.UUID, simSlot *int32, simID *string) (*uuid.UUID, error) {
	if simSlot != nil {
		sim, err := s.simFinder.GetByDeviceAndSlot(ctx, deviceID, *simSlot)
		if err != nil {
			return nil, nil
		}
		return &sim.ID, nil
	}
	if simID != nil && *simID != "" {
		parsed, err := uuid.Parse(*simID)
		if err != nil {
			return nil, apperr.ErrInvalidSimID
		}
		return &parsed, nil
	}
	return nil, nil
}

// CreateIncoming создаёт запись входящего SMS.
func (s *SmsService) CreateIncoming(ctx context.Context, userID, deviceID uuid.UUID, simID *uuid.UUID, phone, message string) (*entity.Sms, error) {
	return s.smsRepo.CreateIncoming(ctx, userID, deviceID, simID, phone, message)
}

// CreateIncomingBatch создаёт несколько входящих SMS за раз.
func (s *SmsService) CreateIncomingBatch(ctx context.Context, userID, deviceID uuid.UUID, items []IncomingItem) error {
	return s.smsRepo.CreateIncomingBatch(ctx, userID, deviceID, items)
}
