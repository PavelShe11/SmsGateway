package handler

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres"
	"github.com/google/uuid"
)

func ptr[T any](v T) *T { return &v }

// Тело вебхука обещано равным REST-ответу по той же сущности — на этом держится
// отсутствие отдельных схем в Swagger. Маппинги живут в разных пакетах по
// направлению зависимостей, поэтому равенство держит тест, а не общий код.
func TestWebhookPayload_MatchesRestResponse(t *testing.T) {
	sms := &entity.Sms{
		ID:                       uuid.New(),
		UserID:                   uuid.New(),
		Message:                  "hello",
		CorrespondentPhoneNumber: "+15551234567",
		Direction:                entity.SmsDirectionOutgoing,
		Status:                   entity.SmsStatusSendError,
		Error:                    ptr("device unreachable"),
		RequestedDeviceID:        ptr(uuid.New()),
		RequestedSimID:           ptr(uuid.New()),
		AssignedDeviceID:         ptr(uuid.New()),
		AssignedAt:               ptr(time.Now()),
		HandedAt:                 ptr(time.Now()),
		DeviceTookID:             ptr(uuid.New()),
		DeviceTookName:           ptr("Pixel 7"),
		SimTookID:                ptr(uuid.New()),
		SimTookSlot:              ptr(int32(1)),
		ToSimSlot:                ptr(int32(0)),
		CreatedAt:                time.Now(),
		UpdatedAt:                time.Now(),
	}

	rest, err := json.Marshal(smsToResponse(sms))
	if err != nil {
		t.Fatalf("marshal rest: %v", err)
	}
	hook, err := json.Marshal(postgres.SmsPayloadForTest(sms))
	if err != nil {
		t.Fatalf("marshal webhook payload: %v", err)
	}

	var a, b map[string]any
	_ = json.Unmarshal(rest, &a)
	_ = json.Unmarshal(hook, &b)
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("webhook payload diverged from REST response:\n rest: %s\n hook: %s", rest, hook)
	}
}

// Тот же контракт для устройств: deviceToResponse и devicePayload обязаны
// сериализовать один набор полей, включая необязательные.
func TestWebhookPayload_DeviceMatchesRestResponse(t *testing.T) {
	device := &entity.Device{
		ID:             uuid.New(),
		UserID:         ptr(uuid.New()),
		Name:           "Kitchen phone",
		ShortID:        "AB12",
		IsActive:       true,
		DefaultSimID:   ptr(uuid.New()),
		Battery:        87,
		IsCharging:     true,
		IsOnline:       true,
		Queue:          3,
		Backlog:        1,
		QueueCapacity:  5,
		BalancerWeight: 10,
		LastOnlineAt:   ptr(time.Now()),
		SimList: []entity.SimInfo{
			{ID: "sim-1", Slot: 0, Operator: "MTS", CarrierID: ptr(int32(250)), PhoneNumber: ptr("+79990001122")},
			{ID: "sim-2", Slot: 1, Operator: "Beeline"},
		},
		CreatedAt:        time.Now(),
		AgentVersion:     ptr("1.4.0"),
		AndroidVersion:   ptr("14"),
		AndroidID:        ptr("abc123"),
		OnlineInstanceID: ptr("instance-1"),
	}

	rest, err := json.Marshal(deviceToResponse(device))
	if err != nil {
		t.Fatalf("marshal rest: %v", err)
	}
	hook, err := json.Marshal(postgres.DevicePayloadForTest(device))
	if err != nil {
		t.Fatalf("marshal webhook payload: %v", err)
	}

	var a, b map[string]any
	_ = json.Unmarshal(rest, &a)
	_ = json.Unmarshal(hook, &b)
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("webhook payload diverged from REST response:\n rest: %s\n hook: %s", rest, hook)
	}
}
