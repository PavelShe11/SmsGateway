package postgres

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/zap"
)

// fakeInstanceRepo — без БД: проверяем только жизненный цикл цикла (первая отметка
// сразу, RemoveInstance на Close), а не сам SQL — тот уже покрыт интеграционным тестом
// Task 2.
type fakeInstanceRepo struct {
	heartbeats int32
	removed    int32
}

func (f *fakeInstanceRepo) Heartbeat(context.Context, string) error {
	atomic.AddInt32(&f.heartbeats, 1)
	return nil
}

func (f *fakeInstanceRepo) RemoveInstance(context.Context, string) error {
	atomic.AddInt32(&f.removed, 1)
	return nil
}

func TestInstanceHeartbeat_BeatsImmediatelyThenRemovesOnClose(t *testing.T) {
	repo := &fakeInstanceRepo{}
	h := NewInstanceHeartbeat(repo, "test-instance", zap.NewNop())

	deadline := time.Now().Add(time.Second)
	for atomic.LoadInt32(&repo.heartbeats) == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if got := atomic.LoadInt32(&repo.heartbeats); got == 0 {
		t.Fatal("expected an immediate heartbeat on start, not just on the first tick")
	}

	if err := h.Close(context.Background()); err != nil {
		t.Fatalf("close: %v", err)
	}
	if got := atomic.LoadInt32(&repo.removed); got != 1 {
		t.Fatalf("expected RemoveInstance called once on Close, got %d", got)
	}
}
