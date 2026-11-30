package service

import (
	"context"
	"errors"
	"fmt"
	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/utils/logger"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"slices"
	"sort"
)

var errDeviceWebhookTargetsChanged = errors.New("device webhook targets changed")

func (s *DeviceService) deviceWebhookTargets(ctx context.Context, id uuid.UUID, sims []entity.SimInfo) ([]uuid.UUID, error) {
	ids := []uuid.UUID{id}
	for _, sim := range sims {
		if sim.PhoneNumber == nil || *sim.PhoneNumber == "" {
			continue
		}
		old, err := s.simRepo.GetByPhoneNumber(ctx, *sim.PhoneNumber)
		if errors.Is(err, apperr.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if old.DeviceID != nil {
			ids = append(ids, *old.DeviceID)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })
	return slices.Compact(ids), nil
}

func (s *DeviceService) withDeviceInfoChanges(ctx context.Context, id uuid.UUID, sims []entity.SimInfo, write func(context.Context) error) error {
	// Повтор нужен только при смене источника SIM между поиском и блокировкой.
	for attempt := 0; attempt < 3; attempt++ {
		err := s.tx.Do(ctx, func(ctx context.Context) error {
			ids, err := s.deviceWebhookTargets(ctx, id, sims)
			if err != nil {
				return err
			}
			before := make(map[uuid.UUID]*entity.Device, len(ids))
			for _, deviceID := range ids {
				if err = s.deviceRepo.LockForWebhook(ctx, deviceID); err != nil {
					return err
				}
				snapshot, e := s.deviceRepo.FindWebhookInfo(ctx, deviceID)
				if e != nil {
					return e
				}
				before[deviceID] = snapshot
			}
			current, err := s.deviceWebhookTargets(ctx, id, sims)
			if err != nil {
				return err
			}
			if !slices.Equal(ids, current) {
				return errDeviceWebhookTargetsChanged
			}
			if err = write(ctx); err != nil {
				return err
			}
			if s.webhooks == nil {
				return nil
			}
			for _, deviceID := range ids {
				old := before[deviceID]
				if old.UserID == nil {
					continue
				}
				fresh, e := s.deviceRepo.FindWebhookInfo(ctx, deviceID)
				if e != nil {
					return e
				}
				if fresh.UserID == nil || *fresh.UserID != *old.UserID {
					continue
				}
				if e = s.webhooks.EnqueueDeviceInfoIfChanged(ctx, *old.UserID, old, fresh); e != nil {
					return e
				}
			}
			return nil
		})
		if !errors.Is(err, errDeviceWebhookTargetsChanged) {
			return err
		}
	}
	return fmt.Errorf("device information changed concurrently: %w", apperr.ErrDBUnavailable)
}

// Переименовать прежнее тело EditDevice в editDeviceWrite без изменения
// валидации/расчёта dispatchNeeded. Удалить из него публикацию SignalConfig;
// после успешного COMMIT её выполняет только эта внешняя обёртка.
func (s *DeviceService) EditDevice(ctx context.Context, id, userID uuid.UUID, isActive *bool, defaultSimID *string, name *string, queueCapacity, balancerWeight *int32) (bool, error) {
	var dispatch bool
	err := s.withDeviceInfoChanges(ctx, id, nil, func(ctx context.Context) error {
		var e error
		dispatch, e = s.editDeviceWrite(ctx, id, userID, isActive, defaultSimID, name, queueCapacity, balancerWeight)
		return e
	})
	if err != nil {
		return false, err
	}
	if isActive != nil || queueCapacity != nil || name != nil {
		if e := s.signals.Publish(ctx, SignalConfig, id); e != nil {
			logger.Ctx(ctx, s.log).Warn("publish config signal failed", zap.Error(e))
		}
	}
	return dispatch, nil
}

// Прежнее тело UpdateHeartbeat переименовать в updateHeartbeatWrite;
// убрать из него публикацию SignalKick, сохранив исходную сигнатуру.
// Факт offline перечитывается с обновлённой строки и обрабатывается после COMMIT.
func (s *DeviceService) UpdateHeartbeat(ctx context.Context, id uuid.UUID, battery int32, charging bool, sims []entity.SimInfo, agent, android *string) ([]uuid.UUID, error) {
	var owners []uuid.UUID
	var online bool
	err := s.withDeviceInfoChanges(ctx, id, sims, func(ctx context.Context) error {
		var e error
		owners, e = s.updateHeartbeatWrite(ctx, id, battery, charging, sims, agent, android)
		if e != nil {
			return e
		}
		d, e := s.deviceRepo.FindByIDRaw(ctx, id)
		if e != nil {
			return e
		}
		online = d.IsOnline
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !online {
		if e := s.signals.Publish(ctx, SignalKick, id); e != nil {
			logger.Ctx(ctx, s.log).Warn("publish kick signal failed", zap.Error(e))
		}
	}
	return owners, nil
}

// Прежнее тело ClaimSimForIncomingSms переименовать в claimSimForIncomingSmsWrite.
func (s *DeviceService) ClaimSimForIncomingSms(ctx context.Context, id uuid.UUID, sim entity.SimInfo) (*uuid.UUID, error) {
	var simID *uuid.UUID
	err := s.withDeviceInfoChanges(ctx, id, []entity.SimInfo{sim}, func(ctx context.Context) error {
		var e error
		simID, e = s.claimSimForIncomingSmsWrite(ctx, id, sim)
		return e
	})
	if err != nil {
		return nil, err
	}
	return simID, nil
}

func (s *DeviceService) enqueueDeviceWebhook(ctx context.Context, userID uuid.UUID, event string, d *entity.Device) error {
	if s.webhooks == nil {
		return nil
	}
	return s.webhooks.EnqueueDevice(ctx, userID, event, d)
}

// Прежнее тело UnbindDevice переименовать в unbindDeviceWrite.
// Из обеих веток удалить SignalKick; вместо emitWebhook вернуть ошибку
// enqueueDeviceWebhook(ctx,userID,WebhookEventDeviceDeleted,snapshot).
func (s *DeviceService) UnbindDevice(ctx context.Context, id, userID uuid.UUID) error {
	err := s.tx.Do(ctx, func(ctx context.Context) error {
		if e := s.deviceRepo.LockForWebhook(ctx, id); e != nil {
			return e
		}
		return s.unbindDeviceWrite(ctx, id, userID)
	})
	if err != nil {
		return err
	}
	if e := s.signals.Publish(ctx, SignalKick, id); e != nil {
		logger.Ctx(ctx, s.log).Warn("publish kick signal failed", zap.Error(e))
	}
	return nil
}
