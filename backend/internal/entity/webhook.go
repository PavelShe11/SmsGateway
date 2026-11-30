package entity

import (
	"time"

	"github.com/google/uuid"
)

type Webhook struct {
	ID             uuid.UUID
	UserID         uuid.UUID
	URL            string
	Events         []string
	IsActive       bool
	LastStatusCode *int32
	LastAttemptAt  *time.Time
	CreatedAt      time.Time
}
