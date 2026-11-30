package service

import (
	"context"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/utils/logger"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type DeliveryRepository interface {
	FindDeliveryForDevice(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) ([]*entity.Sms, error)
	ReserveDelivery(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID) (bool, error)
}

type DeliveryLocator interface {
	DeliveryConnection(uuid.UUID) (uuid.UUID, uuid.UUID, bool)
	CloseConnection(uuid.UUID, uuid.UUID) bool
}

// DeliveryService reserves each attempt in the database before writing to its exact socket.
type DeliveryService struct {
	tx      Transactor
	smsRepo DeliveryRepository
	locator DeliveryLocator
	sender  SmsSender
	log     *zap.Logger
}

func NewDeliveryService(tx Transactor, repo DeliveryRepository, locator DeliveryLocator, sender SmsSender, log *zap.Logger) *DeliveryService {
	return &DeliveryService{tx: tx, smsRepo: repo, locator: locator, sender: sender, log: log.Named("delivery-service")}
}

func (s *DeliveryService) DeliverToDevice(ctx context.Context, deviceID uuid.UUID) {
	userID, connID, local := s.locator.DeliveryConnection(deviceID)
	if !local {
		return
	}
	list, err := s.smsRepo.FindDeliveryForDevice(ctx, deviceID, userID, connID)
	if err != nil {
		logger.Ctx(ctx, s.log).Error("find delivery sms failed", zap.Error(err))
		return
	}
	for _, sms := range list {
		var reserved bool
		err := s.tx.Do(ctx, func(ctx context.Context) error {
			var err error
			reserved, err = s.smsRepo.ReserveDelivery(ctx, sms.ID, deviceID, userID, connID)
			return err
		})
		if err != nil {
			logger.Ctx(ctx, s.log).Error("reserve delivery failed", zap.Error(err))
			return
		}
		if !reserved {
			continue
		}
		if err := s.sender.SendSmsTask(ctx, deviceID, connID, sms); err != nil {
			logger.Ctx(ctx, s.log).Warn("send task failed", zap.String("sms_id", sms.ID.String()), zap.Error(err))
			s.locator.CloseConnection(deviceID, connID)
			return
		}
	}
}
