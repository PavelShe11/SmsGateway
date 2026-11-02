package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

func TestAdapters_DeadDBGivesErrDBUnavailable(t *testing.T) {
	db := deadDB(t)
	ctx, id := context.Background(), uuid.New()
	for name, call := range map[string]func(t *testing.T) error{
		"TxManager.Do": func(t *testing.T) error {
			return NewTxManager(db).Do(ctx, func(context.Context) error {
				t.Error("fn must not run when BeginTx fails")
				return nil
			})
		},
		"SignalPublisher.Publish": func(*testing.T) error {
			return NewSignalPublisher(sqlx.NewDb(db, "pgx")).Publish(ctx, "dispatch", id)
		},
	} {
		t.Run(name, func(t *testing.T) {
			if err := call(t); !errors.Is(err, apperr.ErrDBUnavailable) {
				t.Fatalf("got %v, want apperr.ErrDBUnavailable", err)
			}
		})
	}
}

func TestWebhookEnqueuer_RequiresTransaction(t *testing.T) {
	db := deadDB(t)
	id := uuid.New()
	if err := NewWebhookEnqueuer(NewTxDB(db)).EnqueueDevice(context.Background(), id, "device:deleted", &entity.Device{ID: id}); err == nil || err.Error() != "webhook enqueue requires service transaction" {
		t.Fatalf("got %v, want transaction requirement", err)
	}
}
