package entity

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type SimInfo struct {
	Slot     int    `json:"slot"`
	Operator string `json:"operator"`
}

type Device struct {
	ID           uuid.UUID
	UserID       uuid.UUID
	TokenHash    string
	Name         string
	IsActive     bool
	ToSim        int32
	SmsDelay     int32
	Battery      int32
	IsCharging   bool
	IsOnline     bool
	LastOnlineAt *time.Time
	SimList      []SimInfo
	CreatedAt    time.Time
}

type DeviceBindingCode struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	Code      string
	ExpiresAt time.Time
	CreatedAt time.Time
}

func ParseSimList(raw json.RawMessage) []SimInfo {
	var sims []SimInfo
	if err := json.Unmarshal(raw, &sims); err != nil {
		return nil
	}
	return sims
}
