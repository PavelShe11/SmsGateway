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

type Sms struct {
	ID             uuid.UUID
	UserID         uuid.UUID
	Message        string
	PhoneNumber    string
	Direction      SmsDirection
	Status         string
	DeviceID       *uuid.UUID
	DeviceTookID   *uuid.UUID
	DeviceTookName *string
	ToSim          *int32
	CreatedAt      time.Time
	UpdatedAt      time.Time
}
