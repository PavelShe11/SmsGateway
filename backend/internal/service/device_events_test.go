package service

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

type spyDeviceEventPublisher struct {
	published []struct {
		kind   string
		userID uuid.UUID
	}
}

func (s *spyDeviceEventPublisher) Publish(_ context.Context, kind string, userID uuid.UUID) error {
	s.published = append(s.published, struct {
		kind   string
		userID uuid.UUID
	}{kind, userID})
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
}

func (f *fakeDeviceRepoForHeartbeat) FindUserIDByDeviceID(ctx context.Context, id uuid.UUID) (*uuid.UUID, error) {
	return nil, nil
}

func (f *fakeDeviceRepoForHeartbeat) UpdateHeartbeat(ctx context.Context, id uuid.UUID, battery int32, isCharging bool, agentVersion, androidVersion *string) error {
	return nil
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

	if err := svc.UpdateHeartbeat(context.Background(), uuid.New(), 80, false, nil, nil, nil); err != nil {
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

	if err := svc.UpdateHeartbeat(context.Background(), uuid.New(), 80, false, nil, nil, nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(events.published) != 0 {
		t.Fatal("must not publish when device is not registered on this instance")
	}
}
