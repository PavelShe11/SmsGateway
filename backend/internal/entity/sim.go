package entity

import "github.com/google/uuid"

// Sim — самостоятельная сущность: identity = (UserID, PhoneNumber).
// DeviceID/Slot — nullable текущая позиция, SIM может быть не привязана ни к одному устройству.
type Sim struct {
	ID             uuid.UUID
	UserID         uuid.UUID
	DeviceID       *uuid.UUID
	Slot           *int32
	Operator       string
	SubscriptionID *int64
	CarrierID      *int32
	PhoneNumber    *string
}
