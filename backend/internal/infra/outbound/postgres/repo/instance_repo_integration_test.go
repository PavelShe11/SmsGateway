package repo

import (
	"context"
	"testing"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestInstanceRepo_Heartbeat_UpsertsAndRemoveIsIdempotent(t *testing.T) {
	q, tx := newTestTx(t)
	_ = tx
	r := &InstanceRepo{q: q}
	ctx := context.Background()
	id := "test-instance-" + uuid.NewString()

	if err := r.Heartbeat(ctx, id); err != nil {
		t.Fatalf("first heartbeat (insert path): %v", err)
	}
	if err := r.Heartbeat(ctx, id); err != nil {
		t.Fatalf("second heartbeat (update path): %v", err)
	}

	if err := r.RemoveInstance(ctx, id); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if err := r.RemoveInstance(ctx, id); err != nil {
		t.Fatalf("remove again must be idempotent: %v", err)
	}
}
