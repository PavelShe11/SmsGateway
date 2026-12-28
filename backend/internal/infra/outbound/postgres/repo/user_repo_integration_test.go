package repo

import (
	"context"
	"errors"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
)

func TestUserRepo_DeviceDefaults(t *testing.T) {
	_, tx := newTestTx(t)
	ctx := context.Background()
	repo := NewUserRepo(tx)
	owner, other := insertUser(t, tx), insertUser(t, tx)
	check := func(id uuid.UUID, want entity.DeviceDefaults) {
		t.Helper()
		got, err := repo.GetDeviceDefaults(ctx, id)
		if err != nil || got != want {
			t.Fatalf("GetDeviceDefaults(%s) = %+v, %v, want %+v", id, got, err, want)
		}
	}

	settings := entity.DeviceDefaults{IsActive: false, QueueCapacity: 50, BalancerWeight: 2}
	for _, weight := range []int32{2, 3} {
		settings.BalancerWeight = weight
		if err := repo.UpdateDeviceDefaults(ctx, owner, settings); err != nil {
			t.Fatal(err)
		}
		check(owner, settings)
	}
	check(other, entity.DeviceDefaults{IsActive: true, QueueCapacity: 30, BalancerWeight: 1})

	if _, err := tx.Exec("DELETE FROM users WHERE id = $1", owner); err != nil {
		t.Fatal(err)
	}
	if err := repo.UpdateDeviceDefaults(ctx, owner, settings); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("update after deletion = %v, want ErrNotFound", err)
	}
}
