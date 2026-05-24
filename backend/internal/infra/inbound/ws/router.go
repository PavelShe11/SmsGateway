package ws

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// WsHandler — обработчик конкретного WS-события.
type WsHandler func(ctx context.Context, deviceID uuid.UUID, data json.RawMessage)

// Router маршрутизирует входящие WS-события по зарегистрированным обработчикам.
type Router struct {
	handlers map[string]WsHandler
	log      *zap.Logger
}

func NewRouter(log *zap.Logger) *Router {
	return &Router{
		handlers: make(map[string]WsHandler),
		log:      log,
	}
}

// On регистрирует обработчик для события. Возвращает Router для fluent-цепочки.
func (r *Router) On(event string, h WsHandler) *Router {
	r.handlers[event] = h
	return r
}

// Route диспатчит сообщение зарегистрированному обработчику.
func (r *Router) Route(ctx context.Context, deviceID uuid.UUID, msg wsMessage) {
	h, ok := r.handlers[msg.Event]
	if !ok {
		r.log.Warn("unknown ws event", zap.String("event", msg.Event))
		return
	}
	h(ctx, deviceID, msg.Data)
}
