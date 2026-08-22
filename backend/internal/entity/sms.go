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
	ID                       uuid.UUID
	UserID                   uuid.UUID
	Message                  string
	CorrespondentPhoneNumber string
	Direction                SmsDirection
	Status                   SmsStatus
	Error                    *string
	DeviceID                 *uuid.UUID
	AssignedDeviceID         *uuid.UUID
	DeviceTookID             *uuid.UUID
	DeviceTookName           *string
	SimID                    *uuid.UUID
	SimTookID                *uuid.UUID
	SimTookSlot              *int32
	ToSimSlot                *int32
	CreatedAt                time.Time
	UpdatedAt                time.Time
}
