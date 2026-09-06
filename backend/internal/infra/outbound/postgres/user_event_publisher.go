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

// UserEventPayload — то, что уезжает в pg_notify. Данных не везёт: панель
// перечитывает их обычными GET-эндпоинтами, и к моменту доставки значения
// всё равно могли смениться.
type UserEventPayload struct {
	Kind   string    `json:"kind"`
	UserID uuid.UUID `json:"user_id"`
}

type UserEventPublisher struct{ db *sqlx.DB }

func NewUserEventPublisher(db *sqlx.DB) *UserEventPublisher {
	return &UserEventPublisher{db: db}
}

// Publish идёт обычным соединением из пула: pg_notify — одиночный запрос, и
// выделенное соединение нужно только слушателю, у которого подписка живёт в сессии.
func (p *UserEventPublisher) Publish(ctx context.Context, kind string, userID uuid.UUID) error {
	payload, err := json.Marshal(UserEventPayload{Kind: kind, UserID: userID})
	if err != nil {
		return err
	}
	_, err = p.db.ExecContext(ctx, "SELECT pg_notify($1, $2)", UserEventChannel, string(payload))
	return err
}
