package service

import (
	"context"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// deviceID/otherDeviceID — общие фикстуры для тестов Task 4 (стадия 2 доставки),
// по аналогии с package-level smsID/userID из sms_cancel_test.go.
var (
	deviceID      = uuid.New()
	otherDeviceID = uuid.New()
)

// fakeLocator — «этот инстанс держит сокеты только перечисленных устройств».
type fakeLocator struct{ local map[uuid.UUID]bool }

func (f fakeLocator) Get(id uuid.UUID) (uuid.UUID, bool) {
	if f.local[id] {
		return uuid.New(), true
	}
	return uuid.Nil, false
}

// countingSmsRepo — минимальный SmsRepository для DeliverToDevice: считает обращения к
// FindDeliveryForDevice отдельно от результата, чтобы "foreign device" было видно
// по нулю вызовов, а не по пустому списку.
type countingSmsRepo struct {
	SmsRepository
	findCalls int
	claimed   []*entity.Sms
}

func (r *countingSmsRepo) FindDeliveryForDevice(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) ([]*entity.Sms, error) {
	r.findCalls++
	return r.claimed, nil
}

func (r *countingSmsRepo) ReserveDelivery(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID) (bool, error) {
	return true, nil
}

// Устройство локально — проход оставляет заявку в очереди доставки. В сокет он не пишет
// по построению: у DispatchService нет sender'а. NOTIFY тоже не нужен — сокет держит
// этот же инстанс.
func TestDeliver_LocalDeviceGoesToDeliveryQueue(t *testing.T) {
	signals := &spyPublisher{}
	deliveries := &spyDeliveries{}
	svc := newDispatchServiceForTest(t, dispatchServiceStubs{
		signals: signals, deliveries: deliveries,
		locator: fakeLocator{local: map[uuid.UUID]bool{deviceID: true}},
	})

	svc.deliver(context.Background(), []assignment{{deviceID: deviceID, sms: &entity.Sms{ID: smsID}}})

	if len(deliveries.triggered) != 1 || deliveries.triggered[0] != deviceID {
		t.Fatalf("local device must be scheduled for delivery, got %v", deliveries.triggered)
	}
	if len(signals.published) != 0 {
		t.Fatalf("local device must not be published: %+v", signals.published)
	}
}

// Сокет держит сосед — писать некуда, уезжает сигнал.
func TestDeliver_RemoteDevicePublishesDispatch(t *testing.T) {
	signals := &spyPublisher{}
	deliveries := &spyDeliveries{}
	svc := newDispatchServiceForTest(t, dispatchServiceStubs{signals: signals, deliveries: deliveries})

	svc.deliver(context.Background(), []assignment{{deviceID: deviceID, sms: &entity.Sms{ID: smsID}}})

	if len(deliveries.triggered) != 0 {
		t.Fatalf("remote device must not be scheduled locally: %v", deliveries.triggered)
	}
	if len(signals.published) != 1 || signals.published[0].kind != SignalDispatch {
		t.Fatalf("got %+v, want one dispatch", signals.published)
	}
}

// Сигнал несёт только device_id, и владелец забирает весь хвост телефона одной
// выборкой — пять SMS одному телефону не превращаются в пять нотификаций.
func TestDeliver_OneSignalPerDeviceNotPerSms(t *testing.T) {
	signals := &spyPublisher{}
	svc := newDispatchServiceForTest(t, dispatchServiceStubs{signals: signals})

	svc.deliver(context.Background(), []assignment{
		{deviceID: deviceID, sms: &entity.Sms{ID: uuid.New()}},
		{deviceID: deviceID, sms: &entity.Sms{ID: uuid.New()}},
		{deviceID: otherDeviceID, sms: &entity.Sms{ID: uuid.New()}},
	})

	if len(signals.published) != 2 {
		t.Fatalf("got %d signals, want one per device", len(signals.published))
	}
}

// Сигнал широковещательный: «это не про меня» — штатный исход для всех инстансов,
// кроме одного, и он не должен стоить даже запроса в базу.
func TestDeliverToDevice_ForeignDeviceDoesNothing(t *testing.T) {
	repo := &countingSmsRepo{}
	svc := NewDeliveryService(passTx{}, repo, fakeLocator{}, noopSender{}, zap.NewNop())

	svc.DeliverToDevice(context.Background(), deviceID)

	if repo.findCalls != 0 {
		t.Fatalf("foreign device must not hit the repo, got %d calls", repo.findCalls)
	}
}

func TestDeliverToDevice_LocalDeviceSendsClaimedSms(t *testing.T) {
	sender := &recordingSender{}
	repo := &countingSmsRepo{claimed: []*entity.Sms{{ID: smsID}}}
	svc := NewDeliveryService(passTx{}, repo, fakeLocator{local: map[uuid.UUID]bool{deviceID: true}}, sender, zap.NewNop())

	svc.DeliverToDevice(context.Background(), deviceID)

	if len(sender.sent) != 1 {
		t.Fatalf("got %d writes, want 1", len(sender.sent))
	}
}

// Сигнал dispatch от соседнего инстанса превращается в заявку в очередь доставки, а не
// исполняется в горутине слушателя.
func TestScheduleDelivery_TriggersDeliveryQueue(t *testing.T) {
	deliveries := &spyDeliveries{}
	svc := newDispatchServiceForTest(t, dispatchServiceStubs{deliveries: deliveries})

	svc.ScheduleDelivery(context.Background(), deviceID)

	if len(deliveries.triggered) != 1 || deliveries.triggered[0] != deviceID {
		t.Fatalf("signal must become a delivery request, got %v", deliveries.triggered)
	}
}

func (f fakeLocator) DeliveryConnection(id uuid.UUID) (uuid.UUID, uuid.UUID, bool) {
	user, ok := f.Get(id)
	return user, id, ok
}
func (f fakeLocator) CloseConnection(uuid.UUID, uuid.UUID) bool { return true }
