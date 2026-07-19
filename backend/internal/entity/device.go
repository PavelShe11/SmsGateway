package entity

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type SimInfo struct {
	ID             string  `json:"id,omitempty"`
	Slot           int     `json:"slot"`
	Operator       string  `json:"operator"`
	SubscriptionID *int64  `json:"subscription_id,omitempty"`
	CarrierID      *int32  `json:"carrier_id,omitempty"`
	PhoneNumber    *string `json:"phone_number,omitempty"`
}

type Device struct {
	ID             uuid.UUID
	UserID         uuid.UUID
	TokenHash      string
	Name           string
	ShortID        string
	IsActive       bool
	ToSim          int32
	SmsDelay       int32
	Battery        int32
	IsCharging     bool
	IsOnline       bool
	Queue          int32
	LastOnlineAt   *time.Time
	SimList        []SimInfo
	CreatedAt      time.Time
	AgentVersion   *string
	AndroidVersion *string
	AndroidID      *string
}

type DeviceStatsSummary struct {
	Total      int32
	Online     int32
	TotalQueue int32
}

type MinBatteryDevice struct {
	ID      uuid.UUID
	Name    string
	Battery int32
}

type DeviceBindingSession struct {
	ID        uuid.UUID
	UserID    uuid.UUID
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
