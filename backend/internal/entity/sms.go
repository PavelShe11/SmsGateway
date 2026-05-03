package entity

import (
	"time"

	"github.com/google/uuid"
)

type SmsDirection string

const (
	SmsDirectionOutgoing SmsDirection = "outgoing"
	SmsDirectionIncoming SmsDirection = "incoming"
)

type SmsStatus string

const (
	SmsStatusPending       SmsStatus = "pending"
	SmsStatusProcessing    SmsStatus = "processing"
	SmsStatusSent          SmsStatus = "sent"
	SmsStatusSendError     SmsStatus = "send_error"
	SmsStatusDelivered     SmsStatus = "delivered"
	SmsStatusDeliveryError SmsStatus = "delivery_error"
)

type Sms struct {
	ID             uuid.UUID
	UserID         uuid.UUID
	Message        string
	PhoneNumber    string
	Direction      SmsDirection
	Status         SmsStatus
	DeviceID       *uuid.UUID
	DeviceTookID   *uuid.UUID
	DeviceTookName *string
	ToSim          *int32
	CreatedAt      time.Time
	UpdatedAt      time.Time
}
