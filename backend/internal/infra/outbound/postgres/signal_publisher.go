package postgres

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

// SignalChannel — единственный канал LISTEN/NOTIFY на всю систему.
const SignalChannel = "device_signal"

// SignalPayload — то, что уезжает в pg_notify. Кроме адресата не везёт ничего:
// значения исполнитель перечитывает из БД сам, к моменту получения сигнала они
// могли смениться.
type SignalPayload struct {
	Kind     string    `json:"kind"`
	DeviceID uuid.UUID `json:"device_id"`
}

type SignalPublisher struct{ db *sqlx.DB }

func NewSignalPublisher(db *sqlx.DB) *SignalPublisher { return &SignalPublisher{db: db} }

// Publish идёт обычным соединением из пула: pg_notify — одиночный запрос, и
// выделенное соединение нужно только слушателю, у которого подписка живёт в сессии.
func (p *SignalPublisher) Publish(ctx context.Context, kind string, deviceID uuid.UUID) error {
	payload, err := json.Marshal(SignalPayload{Kind: kind, DeviceID: deviceID})
	if err != nil {
		return err
	}
	_, err = p.db.ExecContext(ctx, "SELECT pg_notify($1, $2)", SignalChannel, string(payload))
	return err
}
