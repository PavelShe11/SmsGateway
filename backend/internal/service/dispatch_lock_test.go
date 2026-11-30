package service

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
)

// lockOrderStore — DispatchStore, пишущий в журнал порядок обращений прохода к БД.
type lockOrderStore struct {
	*fakeStore
	order   *callOrder
	lockErr error
}

func (s *lockOrderStore) LockUser(context.Context, uuid.UUID) error {
	s.order.record("lock")
	return s.lockErr
}

func (s *lockOrderStore) Candidates(ctx context.Context, userID uuid.UUID) ([]*entity.Device, error) {
	s.order.record("candidates")
	return s.fakeStore.Candidates(ctx, userID)
}

// Лок аккаунта — первое обращение к БД внутри транзакции прохода: всё, что делается до
// него, делается вне защиты (§7).
func TestRunPass_TakesAccountLockFirstInsideTransaction(t *testing.T) {
	order := &callOrder{}
	store := &lockOrderStore{fakeStore: newFakeStore(nil, nil, ""), order: order}
	svc := newDispatchServiceForTest(t, dispatchServiceStubs{tx: logTx{order}, store: store})

	if err := svc.RunPass(context.Background(), uuid.New()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := []string{"begin", "lock", "candidates", "commit"}
	if !reflect.DeepEqual(order.calls, want) {
		t.Fatalf("got  %v\nwant %v", order.calls, want)
	}
}

// Лок не взят — проход не начинается: без лока к данным прохода обращаться нельзя.
func TestRunPass_LockErrorAbortsPassBeforeAnyQuery(t *testing.T) {
	order := &callOrder{}
	lockErr := errors.New("dispatch lock taken outside a transaction")
	store := &lockOrderStore{fakeStore: newFakeStore(nil, nil, ""), order: order, lockErr: lockErr}
	svc := newDispatchServiceForTest(t, dispatchServiceStubs{tx: logTx{order}, store: store})

	err := svc.RunPass(context.Background(), uuid.New())

	if !errors.Is(err, lockErr) {
		t.Fatalf("pass must return the lock error, got %v", err)
	}
	want := []string{"begin", "lock", "rollback"}
	if !reflect.DeepEqual(order.calls, want) {
		t.Fatalf("got  %v\nwant %v", order.calls, want)
	}
}
