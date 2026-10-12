package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type spyDeviceEventPublisher struct {
	published []struct {
		kind   string
		userID uuid.UUID
	}
	publishedWithData []struct {
		kind   string
		userID uuid.UUID
		data   string
	}
}

func (s *spyDeviceEventPublisher) Publish(_ context.Context, kind string, userID uuid.UUID) error {
	s.published = append(s.published, struct {
		kind   string
		userID uuid.UUID
	}{kind, userID})
	return nil
}

func (s *spyDeviceEventPublisher) PublishWithData(_ context.Context, kind string, userID uuid.UUID, data string) error {
	s.publishedWithData = append(s.publishedWithData, struct {
		kind   string
		userID uuid.UUID
		data   string
	}{kind, userID, data})
	return nil
}

type fakeDeviceRepoForOffline struct {
	DeviceRepository
	changed bool
}

func (f *fakeDeviceRepoForOffline) SetOffline(ctx context.Context, id, connID uuid.UUID) (bool, error) {
	return f.changed, nil
}

func TestDisconnect_PublishesDeviceEventWhenStillOwnedByThisSocket(t *testing.T) {
	events := &spyDeviceEventPublisher{}
	svc := NewDeviceService(DeviceDeps{
		DeviceRepo: &fakeDeviceRepoForOffline{changed: true},
		Events:     events,
		Log:        zap.NewNop(),
	})
	userID := uuid.New()

	changed, err := svc.Disconnect(context.Background(), uuid.New(), uuid.New(), userID)
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	if len(events.published) != 1 || events.published[0].kind != EventDevice || events.published[0].userID != userID {
		t.Fatalf("got %+v", events.published)
	}
}

func TestDisconnect_SkipsEventWhenAlreadyReconnectedElsewhere(t *testing.T) {
	events := &spyDeviceEventPublisher{}
	svc := NewDeviceService(DeviceDeps{
		DeviceRepo: &fakeDeviceRepoForOffline{changed: false},
		Events:     events,
		Log:        zap.NewNop(),
	})

	changed, err := svc.Disconnect(context.Background(), uuid.New(), uuid.New(), uuid.New())
	if err != nil || changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	if len(events.published) != 0 {
		t.Fatal("device already reconnected elsewhere — must not publish")
	}
}

type fakeDeviceRepoForHeartbeat struct {
	DeviceRepository
	// offline — что репозиторий сообщает об is_online устройства. Нулевое значение
	// означает «онлайн», чтобы существующим тестам фейк не нужно было настраивать.
	offline bool
}

func (f *fakeDeviceRepoForHeartbeat) FindUserIDByDeviceID(ctx context.Context, id uuid.UUID) (*uuid.UUID, error) {
	return nil, nil
}

func (f *fakeDeviceRepoForHeartbeat) UpdateHeartbeat(ctx context.Context, id uuid.UUID, battery int32, isCharging bool, agentVersion, androidVersion *string) (bool, error) {
	return !f.offline, nil
}

type fakeLocatorForHeartbeat struct {
	userID uuid.UUID
	ok     bool
}

func (f *fakeLocatorForHeartbeat) Get(uuid.UUID) (uuid.UUID, bool) { return f.userID, f.ok }

func TestUpdateHeartbeat_PublishesDeviceEventWhenDeviceIsLocal(t *testing.T) {
	events := &spyDeviceEventPublisher{}
	userID := uuid.New()
	svc := NewDeviceService(DeviceDeps{
		DeviceRepo: &fakeDeviceRepoForHeartbeat{},
		Locator:    &fakeLocatorForHeartbeat{userID: userID, ok: true},
		Events:     events,
		Log:        zap.NewNop(),
	})

	if _, err := svc.UpdateHeartbeat(context.Background(), uuid.New(), 80, false, nil, nil, nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(events.published) != 1 || events.published[0].userID != userID {
		t.Fatalf("got %+v", events.published)
	}
}

func TestUpdateHeartbeat_SkipsEventWhenDeviceNotRegisteredLocally(t *testing.T) {
	events := &spyDeviceEventPublisher{}
	svc := NewDeviceService(DeviceDeps{
		DeviceRepo: &fakeDeviceRepoForHeartbeat{},
		Locator:    &fakeLocatorForHeartbeat{ok: false},
		Events:     events,
		Log:        zap.NewNop(),
	})

	if _, err := svc.UpdateHeartbeat(context.Background(), uuid.New(), 80, false, nil, nil, nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(events.published) != 0 {
		t.Fatal("must not publish when device is not registered on this instance")
	}
}

// Heartbeat по живому сокету при offline в БД — рассинхрон: сервис рвёт соединение,
// чтобы устройство вошло в онлайн единственным штатным путём, через Connect.
func TestUpdateHeartbeat_KicksDeviceThatIsOfflineInDB(t *testing.T) {
	signals := &spyPublisher{}
	deviceID := uuid.New()
	svc := NewDeviceService(DeviceDeps{
		DeviceRepo: &fakeDeviceRepoForHeartbeat{offline: true},
		Locator:    &fakeLocatorForHeartbeat{ok: false},
		Signals:    signals,
		Events:     &spyDeviceEventPublisher{},
		Log:        zap.NewNop(),
	})

	if _, err := svc.UpdateHeartbeat(context.Background(), deviceID, 80, false, nil, nil, nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(signals.published) != 1 || signals.published[0].kind != SignalKick || signals.published[0].deviceID != deviceID {
		t.Fatalf("expected one kick for the device, got %+v", signals.published)
	}
}

func TestUpdateHeartbeat_DoesNotKickOnlineDevice(t *testing.T) {
	signals := &spyPublisher{}
	svc := NewDeviceService(DeviceDeps{
		DeviceRepo: &fakeDeviceRepoForHeartbeat{},
		Locator:    &fakeLocatorForHeartbeat{ok: false},
		Signals:    signals,
		Events:     &spyDeviceEventPublisher{},
		Log:        zap.NewNop(),
	})

	if _, err := svc.UpdateHeartbeat(context.Background(), uuid.New(), 80, false, nil, nil, nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(signals.published) != 0 {
		t.Fatalf("online device must not be kicked, got %+v", signals.published)
	}
}

func TestBindDeviceByID_PublishesBoundEventOnRebind(t *testing.T) {
	userID := uuid.New()
	existingDeviceID := uuid.New()
	androidID := "abc123"
	bindingSession := &entity.DeviceBindingSession{ID: uuid.New(), UserID: userID, ExpiresAt: time.Now().Add(time.Minute)}

	bindingRepo := &fakeBindingRepo{session: bindingSession}
	deviceRepo := &fakeDeviceRepoForBind{byAndroidID: &entity.Device{ID: existingDeviceID, AndroidID: &androidID}}
	events := &spyDeviceEventPublisher{}
	svc := NewDeviceService(DeviceDeps{
		DeviceRepo: deviceRepo, BindingRepo: bindingRepo, SessionRepo: &fakeSessionRepoForBind{},
		SmsRepo: &fakeUnbindSmsRepo{}, Events: events, Log: zap.NewNop(),
	})

	if _, _, _, err := svc.BindDeviceByID(context.Background(), bindingSession.ID, "My phone", androidID); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	assertBoundEvent(t, events, bindingSession.ID, existingDeviceID)
}

func TestBindDeviceByID_PublishesBoundEventOnCreate(t *testing.T) {
	userID := uuid.New()
	bindingSession := &entity.DeviceBindingSession{ID: uuid.New(), UserID: userID, ExpiresAt: time.Now().Add(time.Minute)}

	bindingRepo := &fakeBindingRepo{session: bindingSession}
	deviceRepo := &fakeDeviceRepoForBind{}
	events := &spyDeviceEventPublisher{}
	svc := NewDeviceService(DeviceDeps{
		DeviceRepo: deviceRepo, BindingRepo: bindingRepo, SessionRepo: &fakeSessionRepoForBind{}, Events: events, Log: zap.NewNop(),
	})

	device, _, _, err := svc.BindDeviceByID(context.Background(), bindingSession.ID, "My phone", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	assertBoundEvent(t, events, bindingSession.ID, device.ID)
}

func TestBindDeviceByID_DoesNotPublishBoundEventWhenSessionExpired(t *testing.T) {
	bindingSession := &entity.DeviceBindingSession{ID: uuid.New(), UserID: uuid.New(), ExpiresAt: time.Now().Add(-time.Minute)}
	bindingRepo := &fakeBindingRepo{session: bindingSession}
	events := &spyDeviceEventPublisher{}
	svc := NewDeviceService(DeviceDeps{
		DeviceRepo: &fakeDeviceRepoForBind{}, BindingRepo: bindingRepo, SessionRepo: &fakeSessionRepoForBind{}, Events: events, Log: zap.NewNop(),
	})

	if _, _, _, err := svc.BindDeviceByID(context.Background(), bindingSession.ID, "My phone", ""); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	if len(events.publishedWithData) != 0 {
		t.Fatalf("expired session must not publish a bound event, got %+v", events.publishedWithData)
	}
}

// assertBoundEvent — общая проверка для обеих веток успеха: ровно одно событие,
// правильный kind (несёт sessionID) и правильный deviceId в JSON-данных.
func assertBoundEvent(t *testing.T, events *spyDeviceEventPublisher, sessionID, deviceID uuid.UUID) {
	t.Helper()
	if len(events.publishedWithData) != 1 {
		t.Fatalf("expected exactly one bound event, got %+v", events.publishedWithData)
	}
	ev := events.publishedWithData[0]
	if wantKind := "bound:" + sessionID.String(); ev.kind != wantKind {
		t.Fatalf("got kind %q, want %q", ev.kind, wantKind)
	}
	var payload struct {
		DeviceID string `json:"deviceId"`
	}
	if err := json.Unmarshal([]byte(ev.data), &payload); err != nil {
		t.Fatalf("invalid json data %q: %v", ev.data, err)
	}
	if payload.DeviceID != deviceID.String() {
		t.Fatalf("got deviceId %q, want %q", payload.DeviceID, deviceID.String())
	}
}
