package entity

import (
	"time"

	"github.com/google/uuid"
)

type SimInfo struct {
	ID          string  `json:"id,omitempty"`
	Slot        int     `json:"slot"`
	Operator    string  `json:"operator"`
	CarrierID   *int32  `json:"carrier_id,omitempty"`
	PhoneNumber *string `json:"phone_number,omitempty"`
}

type DeviceStatus string

const (
	DeviceStatusSyncing DeviceStatus = "syncing"
	DeviceStatusReady   DeviceStatus = "ready"
)

type Device struct {
	Status           DeviceStatus
	OnlineConnID     *uuid.UUID
	ID               uuid.UUID
	UserID           *uuid.UUID
	Name             string
	ShortID          string
	IsActive         bool
	DefaultSimID     *uuid.UUID
	Battery          int32
	IsCharging       bool
	IsOnline         bool
	Queue            int32
	Backlog          int32
	QueueCapacity    int32
	BalancerWeight   int32
	LastOnlineAt     *time.Time
	SimList          []SimInfo
	CreatedAt        time.Time
	AgentVersion     *string
	AndroidVersion   *string
	AndroidID        *string
	OnlineInstanceID *string
}

// DeviceCounts — счётчики вкладок таблицы устройств панели.
type DeviceCounts struct {
	All      int32
	Online   int32
	Offline  int32
	Active   int32
	Inactive int32
}

type DeviceStatsSummary struct {
	Total        int32
	Online       int32
	TotalQueue   int32
	TotalBacklog int32
	HeldBacklog  int32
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
	// BoundDeviceID — устройство, которое привязалось по этой сессии; nil, пока никто не привязался.
	BoundDeviceID *uuid.UUID
}

// DeviceDefaults — слепок настроек, с которыми заводится каждое новое устройство
// аккаунта. name и default_sim_id в него не входят: первое приезжает из bind-запроса
// телефона, второе ссылается на конкретную SIM.
type DeviceDefaults struct {
	IsActive       bool
	QueueCapacity  int32
	BalancerWeight int32
}
