package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// fakeSmsRepoForCancel — SmsRepository, отдающий фиксированную SMS по FindByID и
// запоминающий, дошёл ли вызов до UpdateStatus (граница §14 должна его перехватить
// раньше, чем он доедет до репозитория).
type fakeSmsRepoForCancel struct {
	SmsRepository
	sms              *entity.Sms
	updateStatusCall bool
}

func (f *fakeSmsRepoForCancel) FindByID(ctx context.Context, id, userID uuid.UUID) (*entity.Sms, error) {
	return f.sms, nil
}

func (f *fakeSmsRepoForCancel) UpdateStatus(ctx context.Context, id, userID uuid.UUID, status entity.SmsStatus, errMsg *string) (*entity.Sms, error) {
	f.updateStatusCall = true
	return f.sms, nil
}

var (
	smsID       = uuid.New()
	userID      = uuid.New()
	otherUserID = uuid.New()
)

// handedSmsOwnedBy — pending SMS, выданная устройству и уже помеченная handed_at;
// deviceOwner — текущий (реальный) владелец этого устройства по fakeDeviceLookup.
func handedSmsOwnedBy(deviceOwner uuid.UUID) *entity.Sms {
	deviceID := uuid.New()
	handedAt := time.Now()
	return &entity.Sms{
		Direction:        entity.SmsDirectionOutgoing,
		ID:               smsID,
		UserID:           userID,
		Status:           entity.SmsStatusPending,
		AssignedDeviceID: &deviceID,
		HandedAt:         &handedAt,
	}
}

// newTestCancelService собирает SmsService с fakeSmsRepoForCancel и fakeDeviceLookup,
// у которого единственное устройство sms.AssignedDeviceID принадлежит owner (или вовсе
// отсутствует, если owner == nil, что даёт ErrNotFound от FindUserIDByDeviceID).
func newTestCancelService(sms *entity.Sms, owner *uuid.UUID) (*SmsService, *fakeSmsRepoForCancel) {
	repo := &fakeSmsRepoForCancel{sms: sms}
	owners := map[uuid.UUID]*uuid.UUID{}
	if sms.AssignedDeviceID != nil && owner != nil {
		owners[*sms.AssignedDeviceID] = owner
	}
	deviceLookup := &fakeDeviceLookup{owners: owners}
	svc := NewSmsService(passTx{}, repo, nil, nil, deviceLookup, nil, nil, zap.NewNop())
	return svc, repo
}

// Пока телефон о задаче не знает — отменять можно.
func TestCancel_AllowedWhileNotHanded(t *testing.T) {
	sms := &entity.Sms{ID: smsID, UserID: userID, Direction: entity.SmsDirectionOutgoing, Status: entity.SmsStatusPending, HandedAt: nil}
	svc, repo := newTestCancelService(sms, nil)

	if err := svc.UpdateStatus(context.Background(), smsID, userID, entity.SmsStatusCanceled, nil); err != nil {
		t.Fatalf("невыданная SMS должна отменяться: %v", err)
	}
	if !repo.updateStatusCall {
		t.Fatalf("UpdateStatus репозитория должен был быть вызван")
	}
}

// После записи в сокет отмена на сервере не отменит ничего на устройстве — она лишь
// разведёт состояния.
func TestCancel_RejectedAfterHanded(t *testing.T) {
	svc, repo := newTestCancelService(handedSmsOwnedBy(userID), &userID)

	err := svc.UpdateStatus(context.Background(), smsID, userID, entity.SmsStatusCanceled, nil)
	if !errors.Is(err, apperr.ErrSmsAlreadyHanded) {
		t.Fatalf("ожидалась ErrSmsAlreadyHanded, got %v", err)
	}
	if repo.updateStatusCall {
		t.Fatalf("UpdateStatus репозитория не должен вызываться при отказе")
	}
}

// Исключение §19: отвязанное устройство новых задач не получает, риска дубля нет, а без
// этой ветки потерянная SIM держала бы SMS вечно без ручного выхода.
func TestCancel_AllowedWhenDeviceNoLongerOurs(t *testing.T) {
	svc, _ := newTestCancelService(handedSmsOwnedBy(otherUserID), &otherUserID)

	if err := svc.UpdateStatus(context.Background(), smsID, userID, entity.SmsStatusCanceled, nil); err != nil {
		t.Fatalf("SMS отвязанного устройства должна отменяться: %v", err)
	}
}

func TestCancel_AllowedWhenDeviceDeleted(t *testing.T) {
	svc, _ := newTestCancelService(handedSmsOwnedBy(userID), nil)

	if err := svc.UpdateStatus(context.Background(), smsID, userID, entity.SmsStatusCanceled, nil); err != nil {
		t.Fatalf("устройства больше нет — держать SMS не за кого: %v", err)
	}
}

// Граница handed_at касается только отмены: отчёты самого устройства через неё проходят
// всегда, иначе взявший задачу телефон не смог бы довести её до конца.
func TestDeviceReports_NotBlockedByHandedAt(t *testing.T) {
	svc, _ := newTestCancelService(handedSmsOwnedBy(userID), &userID)

	if err := svc.UpdateStatus(context.Background(), smsID, userID, entity.SmsStatusProcessing, nil); err != nil {
		t.Fatalf("отчёт устройства не должен упираться в handed_at: %v", err)
	}
}
