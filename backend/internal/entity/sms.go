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

	// Пожелание пользователя (§0): пишется при создании, сервером не меняется.
	RequestedDeviceID *uuid.UUID
	RequestedSimID    *uuid.UUID

	// Выдача сервера (§0): пока не NULL, SMS занимает место в ёмкости этого телефона.
	AssignedDeviceID *uuid.UUID
	AssignedAt       *time.Time
	// Пустой HandedAt — телефон об SMS точно не знает, бронь пересматриваема (§6).
	HandedAt *time.Time
	// DeliveryConnID reserves an attempt for one connection; it is not a device acknowledgement.
	DeliveryConnID *uuid.UUID

	// Факт отправки (§0): кто реально взял задачу в работу и с какой SIM отправил.
	DeviceTookID   *uuid.UUID
	DeviceTookName *string
	SimTookID      *uuid.UUID
	SimTookSlot    *int32

	ToSimSlot *int32
	CreatedAt time.Time
	UpdatedAt time.Time
	// StatusAt is the current event time. Use StatusTime when serializing legacy values.
	StatusAt *time.Time
}

// StatusTime returns the event time, falling back to persisted server timestamps
// for historical records and callers that do not provide an event timestamp.
func (s *Sms) StatusTime() time.Time {
	if s.StatusAt != nil {
		return *s.StatusAt
	}
	if !s.UpdatedAt.IsZero() {
		return s.UpdatedAt
	}
	return s.CreatedAt
}
