package entity

import (
	"encoding/json"
	"github.com/google/uuid"
	"time"
)

type WebhookDelivery struct {
	ID         uuid.UUID
	WebhookID  uuid.UUID
	UserID     uuid.UUID
	URL        string
	EntityType string
	EntityID   uuid.UUID
	Event      string
	Payload    json.RawMessage
	CreateAt   time.Time
	Attempts   int32
	Token      uuid.UUID
}

type WebhookDeliveryResult struct {
	Delivery WebhookDelivery
	Success  bool
	Status   *int32
	RetryIn  time.Duration
}
