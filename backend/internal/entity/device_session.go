package entity

import (
	"time"

	"github.com/google/uuid"
)

type DeviceSession struct {
	ID        uuid.UUID
	DeviceID  uuid.UUID
	UserID    uuid.UUID
	TokenHash string
	CreatedAt time.Time
}
