package entity

import "github.com/google/uuid"

type Sim struct {
	ID       uuid.UUID
	DeviceID uuid.UUID
	Slot     int32
	Operator string
}
