package postgres

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

// UserEventChannel — канал уведомлений панели. Отдельный от SignalChannel:
// сигнал адресован инстансу-владельцу сокета устройства, а событие —
// широковещательное и адресуется пользователем.
const UserEventChannel = "user_event"

// UserEventPayload — то, что уезжает в pg_notify. Данных в основном не везёт: панель
// перечитывает их обычными GET-эндпоинтами, и к моменту доставки значения
// всё равно могли смениться. Data — точечное исключение для событий, которым
// нужно адресно донести небольшую полезную нагрузку (см. DeviceService.notifyBound).
type UserEventPayload struct {
	Kind   string    `json:"kind"`
	UserID uuid.UUID `json:"user_id"`
	Data   string    `json:"data,omitempty"`
}

type UserEventPublisher struct{ db *sqlx.DB }

func NewUserEventPublisher(db *sqlx.DB) *UserEventPublisher {
	return &UserEventPublisher{db: db}
}

// Publish идёт обычным соединением из пула: pg_notify — одиночный запрос, и
// выделенное соединение нужно только слушателю, у которого подписка живёт в сессии.
func (p *UserEventPublisher) Publish(ctx context.Context, kind string, userID uuid.UUID) error {
	return p.publish(ctx, kind, userID, "")
}

// PublishWithData — см. UserEventPayload.Data.
func (p *UserEventPublisher) PublishWithData(ctx context.Context, kind string, userID uuid.UUID, data string) error {
	return p.publish(ctx, kind, userID, data)
}

func (p *UserEventPublisher) publish(ctx context.Context, kind string, userID uuid.UUID, data string) error {
	payload, err := json.Marshal(UserEventPayload{Kind: kind, UserID: userID, Data: data})
	if err != nil {
		return err
	}
	_, err = p.db.ExecContext(ctx, "SELECT pg_notify($1, $2)", UserEventChannel, string(payload))
	return WrapUnavailable(err)
}
