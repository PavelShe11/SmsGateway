package service

import (
	"context"
	"github.com/PavelShe11/SmsGateway/backend/utils/logger"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// DeliveryService — стадия 3 (§7): пометка handed_at и запись в сокет. Отдельно от
// DispatchService: запись может ждать до 10 секунд и идёт в своём пуле (очередь доставки),
// а от прохода ей нужен только результат в БД — «зафиксировано, handed_at пуст».
type DeliveryService struct {
	smsRepo SmsRepository
	locator DeviceLocator
	sender  SmsSender
	log     *zap.Logger
}

func NewDeliveryService(smsRepo SmsRepository, locator DeviceLocator, sender SmsSender, log *zap.Logger) *DeliveryService {
	return &DeliveryService{smsRepo: smsRepo, locator: locator, sender: sender, log: log.Named("delivery-service")}
}

// DeliverToDevice — стадия 3 (§7): исполнение заявки на доставку воркером очереди
// доставки, на инстансе-владельце сокета. Выдача уже зафиксирована стадией 1, поэтому ни
// лока, ни повторного подбора здесь нет: только пометка и запись в сокет. Не владеет
// сокетом — молча выходит: сигнал dispatch широковещательный, и «это не про меня» —
// штатный исход для всех, кроме одного.
func (s *DeliveryService) DeliverToDevice(ctx context.Context, deviceID uuid.UUID) {
	if _, local := s.locator.Get(deviceID); !local {
		return
	}
	list, err := s.smsRepo.FindClaimedUnhandedForDevice(ctx, deviceID)
	if err != nil {
		logger.Ctx(ctx, s.log).Error("find claimed sms failed",
			zap.String("device_id", deviceID.String()), zap.Error(err))
		return
	}
	for _, sms := range list {
		s.hand(ctx, deviceID, sms)
	}
}

// hand — пометка ставится ДО записи в сокет и снимается, если запись не удалась (§7).
// Порядок «сначала пометка, потом запись» закрывает окно, в котором параллельный проход
// увидел бы handed_at IS NULL и отдал SMS другому телефону, — и смещает все сбои в
// безопасную сторону: падение между пометкой и записью даёт задержку (SMS ждёт телефон,
// который её не получал, до реконнекта), а не дубль.
func (s *DeliveryService) hand(ctx context.Context, deviceID uuid.UUID, sms *entity.Sms) {
	marked, err := s.smsRepo.MarkHanded(ctx, sms.ID, deviceID)
	if err != nil {
		logger.Ctx(ctx, s.log).Error("mark handed failed", zap.String("sms_id", sms.ID.String()), zap.Error(err))
		return
	}
	if !marked {
		// Пометку успел поставить кто-то другой — значит и в сокет пишет он.
		// Задвоения быть не может: сокет телефона существует в одном экземпляре (§7).
		return
	}

	if err := s.sender.SendSmsTask(ctx, deviceID, sms); err != nil {
		logger.Ctx(ctx, s.log).Warn("send task:send_sms failed, releasing handed_at",
			zap.String("sms_id", sms.ID.String()),
			zap.String("device_id", deviceID.String()),
			zap.Error(err))
		if err := s.smsRepo.UnmarkHanded(ctx, sms.ID, deviceID); err != nil {
			logger.Ctx(ctx, s.log).Error("unmark handed failed", zap.String("sms_id", sms.ID.String()), zap.Error(err))
		}
		return
	}
	logger.Ctx(ctx, s.log).Info("task:send_sms sent",
		zap.String("sms_id", sms.ID.String()), zap.String("device_id", deviceID.String()))
}
