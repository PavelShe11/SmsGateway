package handler

import (
	"github.com/PavelShe11/SmsGateway/backend/utils/logger"
	"net/http"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common/controller"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

const (
	// coalesceWindow — окно схлопывания. На каждый кадр панель делает 2–3 GET: при 500 мс
	// активная рассылка давала до 6 rps с вкладки и упиралась в лимит сессии. Пакет входящих
	// SMS по-прежнему становится одним кадром; цена — обновление панели с задержкой до 2 с.
	coalesceWindow = 2 * time.Second
	// sseHeartbeat — периодический комментарный кадр: без трафика промежуточный
	// прокси закрывает соединение как idle.
	sseHeartbeat = 25 * time.Second
)

// EventSubscriber — часть controller.EventBus, нужная хендлеру.
type EventSubscriber interface {
	Subscribe(userID uuid.UUID) (<-chan controller.Event, func())
}

type EventsHandler struct {
	bus EventSubscriber
	log *zap.Logger
}

func NewEventsHandler(bus EventSubscriber, log *zap.Logger) *EventsHandler {
	return &EventsHandler{bus: bus, log: log.Named("events-handler")}
}

// Stream godoc
//
//	@Summary		Поток событий панели (SSE)
//	@Description	Держит соединение открытым и присылает уведомления об изменениях: `sms` и `device` приходят без данных (клиент перечитывает REST-эндпоинт), остальные виды событий могут нести небольшую JSON-полезную нагрузку в data.
//	@Tags			events
//	@Produce		text/event-stream
//	@Success		200	{string}	string	"поток кадров text/event-stream"
//	@Failure		401	{object}	common.ErrorResponse
//	@Security		sessionAuth
//	@Router			/events [get]
func (h *EventsHandler) Stream(c *gin.Context) {
	// SessionAuth мягкий: он кладёт user_id или пропускает запрос дальше, поэтому
	// проверка обязана быть явной — как в stats.go.
	userIDVal, ok := c.Get("user_id")
	if !ok {
		common.RespondUnauthorized(c)
		return
	}
	userID := userIDVal.(uuid.UUID)

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	// Буферизующий прокси иначе копит кадры, и клиент молчит до заполнения буфера.
	c.Header("X-Accel-Buffering", "no")

	rc := http.NewResponseController(c.Writer)
	// Снимаем WriteTimeout и ReadTimeout сервера только для этого соединения: стрим живёт
	// минутами. Дедлайн чтения тоже рвёт поток: net/http фоном читает соединение, чтобы
	// заметить уход клиента, и по истечении ReadTimeout отменяет контекст запроса.
	if err := rc.SetWriteDeadline(time.Time{}); err != nil {
		logger.Ctx(c.Request.Context(), h.log).Warn("cannot clear write deadline for sse", zap.Error(err))
	}
	if err := rc.SetReadDeadline(time.Time{}); err != nil {
		logger.Ctx(c.Request.Context(), h.log).Warn("cannot clear read deadline for sse", zap.Error(err))
	}

	ch, cancel := h.bus.Subscribe(userID)
	defer cancel()

	write := func(s string) bool {
		if _, err := c.Writer.WriteString(s); err != nil {
			return false
		}
		return rc.Flush() == nil
	}

	// Первый кадр сразу: он переводит EventSource в состояние open, по которому
	// фронт понимает, что streaming в этой среде проходит.
	if !write(": connected\n\n") {
		return
	}

	heartbeat := time.NewTicker(sseHeartbeat)
	defer heartbeat.Stop()

	pending := make(map[string]string)
	var flush <-chan time.Time

	for {
		select {
		case ev := <-ch:
			pending[ev.Kind] = ev.Data
			// Таймер заводится только первым событием окна: перезапуск на каждом
			// превратил бы непрерывный поток изменений в бесконечную отсрочку.
			if flush == nil {
				flush = time.After(coalesceWindow)
			}

		case <-flush:
			for kind, data := range pending {
				if data == "" {
					data = "{}"
				}
				if !write("event: " + kind + "\ndata: " + data + "\n\n") {
					return
				}
				delete(pending, kind)
			}
			flush = nil

		case <-heartbeat.C:
			if !write(": ping\n\n") {
				return
			}

		case <-c.Request.Context().Done():
			// Закрытая вкладка. Отписка — в defer выше.
			return
		}
	}
}
