package service

import (
	"context"
	"errors"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// fakeSmsRepoCreateCapture записывает SMS, дошедшую до Create, — чтобы проверить, что
// from_phone_number резолвится в RequestedSimID ДО записи, а не остаётся сырым номером.
type fakeSmsRepoCreateCapture struct {
	SmsRepository
	created *entity.Sms
}

func (f *fakeSmsRepoCreateCapture) Create(_ context.Context, sms *entity.Sms) (*entity.Sms, error) {
	sms.ID = uuid.New()
	f.created = sms
	return sms, nil
}

// from_phone_number — альтернативный способ адресации (по номеру, а не по sim_id), и его
// резолюция — то же бизнес-решение, что и остальная валидация цели отправки
// (validateSendTarget): обе живут в сервисе, а не в HTTP-хендлере, который раньше дважды
// повторял эту логику через отдельный SimFinder.
func TestSend_FromPhoneNumberResolvesToSim(t *testing.T) {
	userID := uuid.New()
	simID := uuid.New()
	phone := "+79990000001"

	repo := &fakeSmsRepoCreateCapture{}
	// GetByUserIDAndPhoneNumber резолвит номер, а следом validateSendTarget заново ищет ту
	// же SIM по ID (§0) — тот же двойной проход, что был и в прежнем handler-коде; SIM без
	// владельца (DeviceID нет) была бы отвергнута как ErrSimNotOwned, поэтому владелец
	// нужен в фейке явно.
	deviceID := uuid.New()
	simFinder := &fakeSimFinder{
		byPhone: map[string]entity.Sim{phone: {ID: simID}},
		sims:    map[uuid.UUID]entity.Sim{simID: {ID: simID, DeviceID: &deviceID}},
	}
	deviceLookup := &fakeDeviceLookup{owners: map[uuid.UUID]*uuid.UUID{deviceID: &userID}}
	spy := &spyDispatchTx{}
	svc := NewSmsService(repo, nil, noopSender{}, simFinder, deviceLookup, spy, nil, noopEventPublisher{}, nil, zap.NewNop())

	if _, err := svc.Send(context.Background(), userID, "hi", "+70000000000", nil, nil, &phone); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.created == nil {
		t.Fatal("SMS должна была дойти до Create")
	}
	if repo.created.RequestedSimID == nil || *repo.created.RequestedSimID != simID {
		t.Fatalf("from_phone_number должен резолвиться в RequestedSimID, got %v", repo.created.RequestedSimID)
	}
}

// Три способа адресации (device_id/sim_id/from_phone_number) взаимоисключающие — правило
// одно, и оно должно жить там же, где сама резолюция, а не проверяться отдельно в другом
// слое до вызова сервиса.
func TestSend_FromPhoneNumberConflictsWithOtherTargets(t *testing.T) {
	phone := "+79990000001"
	deviceID := uuid.New()
	simID := uuid.New()

	tests := []struct {
		name     string
		deviceID *uuid.UUID
		simID    *uuid.UUID
	}{
		{"conflicts with requested_device_id", &deviceID, nil},
		{"conflicts with requested_sim_id", nil, &simID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeSmsRepoCreateCapture{}
			svc := NewSmsService(repo, nil, noopSender{}, &fakeSimFinder{}, nil, nil, nil, noopEventPublisher{}, nil, zap.NewNop())

			_, err := svc.Send(context.Background(), uuid.New(), "hi", "+70000000000", tt.deviceID, tt.simID, &phone)
			if !errors.Is(err, apperr.ErrFromPhoneNumberConflict) {
				t.Fatalf("got %v, want ErrFromPhoneNumberConflict", err)
			}
			if repo.created != nil {
				t.Fatal("конфликт должен отбиваться до Create")
			}
		})
	}
}

// Номер не принадлежит ни одной SIM аккаунта — отдельная ошибка, не общий ErrNotFound:
// иначе она ушла бы в 500 вместо 400 (см. маппинг в handler/sms.go).
func TestSend_FromPhoneNumberNotFound(t *testing.T) {
	phone := "+79990000009"
	repo := &fakeSmsRepoCreateCapture{}
	svc := NewSmsService(repo, nil, noopSender{}, &fakeSimFinder{}, nil, nil, nil, noopEventPublisher{}, nil, zap.NewNop())

	_, err := svc.Send(context.Background(), uuid.New(), "hi", "+70000000000", nil, nil, &phone)
	if !errors.Is(err, apperr.ErrFromPhoneNumberNotFound) {
		t.Fatalf("got %v, want ErrFromPhoneNumberNotFound", err)
	}
	if repo.created != nil {
		t.Fatal("ненайденный номер должен отбиваться до Create")
	}
}
