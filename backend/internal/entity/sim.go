package entity

import "github.com/google/uuid"

// Sim — самостоятельная сущность: identity = PhoneNumber (глобально), либо позиция
// (DeviceID, Slot), если номер неизвестен. Владелец не хранится отдельным полем —
// выводится транзитивно через DeviceID -> devices.user_id (см.
// docs/plans/2026-07-28-sim-ownership-lifecycle.md).
type Sim struct {
	ID          uuid.UUID
	DeviceID    *uuid.UUID
	Slot        *int32
	Operator    string
	CarrierID   *int32
	PhoneNumber *string
}
