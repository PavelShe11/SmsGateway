package service

import (
	"context"
	"errors"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"testing"
)

type deliveryRepoFake struct {
	list         []*entity.Sms
	reserved     bool
	err          error
	reserveCalls int
}

func (r *deliveryRepoFake) FindDeliveryForDevice(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) ([]*entity.Sms, error) {
	return r.list, nil
}
func (r *deliveryRepoFake) ReserveDelivery(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID) (bool, error) {
	r.reserveCalls++
	return r.reserved, r.err
}

type deliveryLocatorFake struct{ closed int }

func (*deliveryLocatorFake) DeliveryConnection(uuid.UUID) (uuid.UUID, uuid.UUID, bool) {
	return uuid.New(), uuid.New(), true
}
func (l *deliveryLocatorFake) CloseConnection(uuid.UUID, uuid.UUID) bool { l.closed++; return true }

func TestDeliveryReservesBothHandedAndUnhandedBeforeSending(t *testing.T) {
	repo := &deliveryRepoFake{list: []*entity.Sms{{ID: uuid.New()}, {ID: uuid.New()}}, reserved: true}
	sender := &recordingSender{}
	NewDeliveryService(passTx{}, repo, &deliveryLocatorFake{}, sender, zap.NewNop()).DeliverToDevice(context.Background(), uuid.New())
	if len(sender.sent) != 2 || repo.reserveCalls != 2 {
		t.Fatal("both assigned kinds must share reservation path")
	}
}
func TestDeliveryDoesNotWriteOnReserveFailureOrLostRace(t *testing.T) {
	for _, err := range []error{nil, errors.New("database unavailable")} {
		repo := &deliveryRepoFake{list: []*entity.Sms{{ID: uuid.New()}}, err: err}
		sender := &recordingSender{}
		NewDeliveryService(passTx{}, repo, &deliveryLocatorFake{}, sender, zap.NewNop()).DeliverToDevice(context.Background(), uuid.New())
		if len(sender.sent) != 0 {
			t.Fatal("unreserved payload reached socket")
		}
	}
}
func TestRunPassDeliversWithoutNewAssignmentAtFullCapacity(t *testing.T) {
	store := newFakeStore(devices("A"), nil, "least_loaded")
	store.devices[0].queue = store.devices[0].capacity
	store.deliveryIDs = []uuid.UUID{store.devices[0].id}
	deliveries := &spyDeliveries{}
	svc := NewDispatchService(store, store, alwaysLocalLocator{}, nil, deliveries, zap.NewNop())
	if err := svc.RunPass(context.Background(), store.userID); err != nil {
		t.Fatal(err)
	}
	if len(deliveries.triggered) != 1 || store.stateSaved {
		t.Fatal("delivery must survive empty assignment without advancing strategy")
	}
}
