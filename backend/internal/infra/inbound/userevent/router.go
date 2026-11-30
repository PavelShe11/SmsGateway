package userevent

import (
	"context"
	"encoding/json"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// Publisher — часть controller.EventBus, нужная роутеру. Локальный узкий
// интерфейс, как Disconnector/Reconnector в signal.RouterDeps.
type Publisher interface {
	Publish(userID uuid.UUID, kind, data string)
}

// Router разбирает payload канала user_event и раскладывает событие по
// подписчикам. Ни решений, ни походов в БД: вид события едет в payload,
// а что с ним делать — знает получатель на другом конце SSE.
type Router struct {
	bus Publisher
	log *zap.Logger
}

func NewRouter(bus Publisher, log *zap.Logger) *Router {
	return &Router{bus: bus, log: log.Named("user-event-router")}
}

func (r *Router) Handle(_ context.Context, payload []byte) {
	var p postgres.UserEventPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		r.log.Warn("invalid user event payload", zap.String("payload", string(payload)), zap.Error(err))
		return
	}
	r.bus.Publish(p.UserID, p.Kind, p.Data)
}
