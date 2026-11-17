package service

import (
	"context"
	"errors"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

func (r *whDeviceRepo) MarkReady(_ context.Context, id, user, conn uuid.UUID, instance string) (bool, error) {
	d := r.devices[id]
	if d.UserID == nil || *d.UserID != user || d.OnlineConnID == nil || *d.OnlineConnID != conn || d.Status != entity.DeviceStatusSyncing {
		return false, nil
	}
	d.Status = entity.DeviceStatusReady
	return true, nil
}
func (r *whDeviceRepo) SetOnline(_ context.Context, id, conn uuid.UUID, instance string) error {
	d := r.devices[id]
	d.IsOnline = true
	d.OnlineConnID = &conn
	d.Status = entity.DeviceStatusSyncing
	return nil
}
func (r *whDeviceRepo) SetOffline(_ context.Context, id, conn uuid.UUID) (bool, error) {
	d := r.devices[id]
	if d.OnlineConnID == nil || *d.OnlineConnID != conn {
		return false, nil
	}
	d.IsOnline = false
	d.Status = entity.DeviceStatusSyncing
	return true, nil
}

func TestDeviceReadyWebhookTransaction(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(map[bool]string{false: "success and duplicate", true: "webhook rollback"}[fail], func(t *testing.T) {
			user, id, conn := uuid.New(), uuid.New(), uuid.New()
			repo := &whDeviceRepo{devices: map[uuid.UUID]*entity.Device{id: {ID: id, UserID: &user, OnlineConnID: &conn, IsOnline: true, Status: entity.DeviceStatusSyncing}}}
			hooks := &whDeviceEnqueuer{}
			if fail {
				hooks.err = errors.New("webhook unavailable")
			}
			calls := []string{}
			svc := NewDeviceService(DeviceDeps{Tx: whDeviceTx{repo}, DeviceRepo: repo, Webhooks: hooks, Tasks: readyTasks{calls: &calls}, Log: zap.NewNop()})
			err := svc.Ready(context.Background(), id, user, conn)
			if !errors.Is(err, hooks.err) {
				t.Fatalf("err %v", err)
			}
			if fail {
				if repo.devices[id].Status != entity.DeviceStatusSyncing || len(calls) != 0 {
					t.Fatalf("not rolled back: %+v %v", repo.devices[id], calls)
				}
				return
			}
			if len(hooks.changes) != 1 || hooks.changes[0][0].Status != entity.DeviceStatusSyncing || hooks.changes[0][1].Status != entity.DeviceStatusReady {
				t.Fatalf("missing transition: %v", hooks.changes)
			}
			if err := svc.Ready(context.Background(), id, user, conn); err != nil {
				t.Fatal(err)
			}
			if len(hooks.changes) != 1 {
				t.Fatal("duplicate webhook")
			}
		})
	}
}

func TestDeviceConnectionReadinessWebhooks(t *testing.T) {
	user, id, oldConn, newConn := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	repo := &whDeviceRepo{devices: map[uuid.UUID]*entity.Device{id: {ID: id, UserID: &user, OnlineConnID: &oldConn, IsOnline: true, Status: entity.DeviceStatusReady}}}
	hooks := &whDeviceEnqueuer{}
	svc := NewDeviceService(DeviceDeps{Tx: whDeviceTx{repo}, DeviceRepo: repo, Webhooks: hooks, Notifier: &spyNotifier{}, Log: zap.NewNop()})
	if err := svc.Connect(context.Background(), repo.devices[id], user, newConn); err != nil {
		t.Fatal(err)
	}
	if len(hooks.changes) != 1 || hooks.changes[0][0].Status != entity.DeviceStatusReady || hooks.changes[0][1].Status != entity.DeviceStatusSyncing {
		t.Fatalf("connection change not snapshotted: %v", hooks.changes)
	}
	hooks.err = errors.New("cannot persist webhook")
	repo.devices[id].Status = entity.DeviceStatusReady
	if changed, err := svc.Disconnect(context.Background(), id, newConn); !errors.Is(err, hooks.err) || !changed {
		t.Fatalf("disconnect %v %v", changed, err)
	}
	if repo.devices[id].Status != entity.DeviceStatusReady || !repo.devices[id].IsOnline {
		t.Fatal("disconnect not rolled back")
	}
}
