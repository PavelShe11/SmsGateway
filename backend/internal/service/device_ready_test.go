package service

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"reflect"
	"testing"
)

type readyRepo struct {
	DeviceRepository
	changed bool
	err     error
	calls   *[]string
}

func (r readyRepo) MarkReady(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, string) (bool, error) {
	*r.calls = append(*r.calls, "ready")
	return r.changed, r.err
}

type readyTx struct{ calls *[]string }

func (t readyTx) Do(ctx context.Context, f func(context.Context) error) error {
	*t.calls = append(*t.calls, "begin")
	if err := f(ctx); err != nil {
		*t.calls = append(*t.calls, "rollback")
		return err
	}
	*t.calls = append(*t.calls, "commit")
	return nil
}

type readyTasks struct {
	calls *[]string
	err   error
}

func (e readyTasks) Enqueue(context.Context, uuid.UUID) error {
	*e.calls = append(*e.calls, "enqueue")
	return e.err
}
func (e readyTasks) Wake() { *e.calls = append(*e.calls, "wake") }
func TestDeviceReadyTransaction(t *testing.T) {
	for _, tt := range []struct {
		name    string
		changed bool
		err     error
		want    []string
	}{
		{"ready", true, nil, []string{"begin", "ready", "enqueue", "commit", "wake"}},
		{"stale or duplicate", false, nil, []string{"begin", "ready", "commit"}},
		{"enqueue fails", true, errors.New("enqueue"), []string{"begin", "ready", "enqueue", "rollback"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var calls []string
			s := NewDeviceService(DeviceDeps{Tx: readyTx{&calls}, DeviceRepo: readyRepo{changed: tt.changed, calls: &calls}, Tasks: readyTasks{calls: &calls, err: tt.err}, Log: zap.NewNop()})
			err := s.Ready(context.Background(), uuid.New(), uuid.New(), uuid.New())
			if !errors.Is(err, tt.err) {
				t.Fatalf("err %v", err)
			}
			if !reflect.DeepEqual(calls, tt.want) {
				t.Fatalf("calls %v want %v", calls, tt.want)
			}
		})
	}
}
