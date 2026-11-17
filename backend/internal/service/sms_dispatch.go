package service

import (
	"context"
	"fmt"
	"github.com/PavelShe11/SmsGateway/backend/utils/logger"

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
