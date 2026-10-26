package postgres

import "github.com/google/uuid"

// UserEventChannel — канал уведомлений панели. Пишут в него триггеры БД
// (миграции 000040, 000041), слушает user_event-слушатель каждого инстанса.
const UserEventChannel = "user_event"

// UserEventPayload — то, что триггеры кладут в pg_notify. Data несёт только
// bound:<session_id> ({"deviceId": "..."}); остальные виды данных не везут.
type UserEventPayload struct {
	Kind   string    `json:"kind"`
	UserID uuid.UUID `json:"user_id"`
	Data   string    `json:"data,omitempty"`
}
