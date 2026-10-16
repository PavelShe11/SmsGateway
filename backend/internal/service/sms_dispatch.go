package service

import (
	"context"
	"fmt"
	"github.com/PavelShe11/SmsGateway/backend/utils/logger"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// DispatchForUser — вход для триггеров (§5): ставит задачу на проход по аккаунту и
// возвращается, не дожидаясь прохода. Ошибку не возвращает: у триггера нет никого, кому
// о неудаче постановки можно было бы сообщить, а сама операция триггера уже состоялась.
//
// Контекст отвязан от отмены намеренно: триггер приходит с контекстом запроса, и клиент,
// оборвавший соединение сразу после создания SMS, иначе оставил бы её без задачи.
//
// Записи SMS (Send, UpdateDeviceTook) этим входом не пользуются: они вставляют задачу в
// своей транзакции через enqueueTask и будят воркеры после коммита.
func (s *SmsService) DispatchForUser(ctx context.Context, userID uuid.UUID) {
	if err := s.enqueueTask(context.WithoutCancel(ctx), userID); err != nil {
		logger.Ctx(ctx, s.log).Error("enqueue dispatch task failed", zap.String("user_id", userID.String()), zap.Error(err))
		return
	}
	s.wakeDispatch()
}

// enqueueTask вставляет задачу на проход и возвращает ошибку: внутри транзакции
// проглоченная ошибка недопустима (см. Transactor). Воркеры не будит — это делает
// wakeDispatch после коммита. tasks == nil в тестах, которым постановка не важна.
func (s *SmsService) enqueueTask(ctx context.Context, userID uuid.UUID) error {
	if s.tasks == nil {
		return nil
	}
	if err := s.tasks.Enqueue(ctx, userID); err != nil {
		return fmt.Errorf("enqueue dispatch task: %w", err)
	}
	return nil
}

func (s *SmsService) wakeDispatch() {
	if s.tasks != nil {
		s.tasks.Wake()
	}
}

// DispatchForDevice — вход для триггеров, у которых устройство известно (3 и 5, §5).
// Сначала переотправка задач с проставленным handed_at — здесь же, в горутине
// хендшейка, — потом задача на обычный проход по парку.
//
// Порядок — вопрос FIFO, а не корректности: старые задачи созданы раньше новых, логично
// отдать их первыми. На гейт он не влияет — непереотправленные задачи и так считаются
// занимающими места (§2), поэтому число свободных мест одинаково в любом порядке.
//
// Проход идёт по всему парку, а не по одному устройству: полный проход — надмножество
// узкого (см. «Сознательное отступление от §7» в шапке плана).
func (s *SmsService) DispatchForDevice(ctx context.Context, device *entity.Device) {
	if device.UserID == nil {
		return // отвязано: новых задач не даём, только дослать статус уже взятого (§19)
	}
	s.resendHanded(ctx, device.ID)
	s.DispatchForUser(ctx, *device.UserID)
}

// resendHanded — привязано только к триггеру 3 (WS-подключение): это единственный момент,
// когда телефон переходит из офлайна в онлайн. Выдача не переигрывается — assigned_device_id
// уже стоит, шлётся только task:send_sms (§8).
func (s *SmsService) resendHanded(ctx context.Context, deviceID uuid.UUID) {
	handed, err := s.smsRepo.FindHandedForDevice(ctx, deviceID)
	if err != nil {
		logger.Ctx(ctx, s.log).Error("find handed sms failed", zap.String("device_id", deviceID.String()), zap.Error(err))
		return
	}
	for _, sms := range handed {
		if err := s.sender.SendSmsTask(ctx, deviceID, sms); err != nil {
			// handed_at не снимаем: телефон, возможно, задачу уже получил в прошлый раз,
			// и вернуть её в общий подбор значило бы рискнуть дублем (§16).
			logger.Ctx(ctx, s.log).Warn("resend task:send_sms failed",
				zap.String("sms_id", sms.ID.String()), zap.Error(err))
			return // порядок FIFO важнее — на первой же неудаче останавливаемся
		}
	}
}
