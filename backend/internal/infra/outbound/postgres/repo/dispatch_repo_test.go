package repo

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

// Лок вне транзакции снялся бы сразу и ничего не защитил — вызов обязан вернуть ошибку,
// не дойдя до базы.
func TestDispatchRepo_LockUserOutsideTransactionFails(t *testing.T) {
	r := NewDispatchRepo(nil) // до базы дело дойти не должно

	if err := r.LockUser(context.Background(), uuid.New()); err == nil {
		t.Fatal("lock outside a transaction must fail")
	}
}
