package entity

import (
	"time"

	"github.com/google/uuid"
)

type ApiKey struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	Name       string
	KeyHash    string
	IsActive   bool
	CreatedAt  time.Time
	LastUsedAt *time.Time
}
