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
		"WebhookEnqueuer.EnqueueDevice": func(*testing.T) error {
			return NewWebhookEnqueuer(NewTxDB(db)).EnqueueDevice(ctx, id, "device:online", &entity.Device{ID: id})
		},
		"SignalPublisher.Publish": func(*testing.T) error {
			return NewSignalPublisher(sqlx.NewDb(db, "pgx")).Publish(ctx, "dispatch", id)
		},
		"UserEventPublisher.Publish": func(*testing.T) error {
			return NewUserEventPublisher(sqlx.NewDb(db, "pgx")).Publish(ctx, "sms", id)
		},
	} {
		t.Run(name, func(t *testing.T) {
			if err := call(t); !errors.Is(err, apperr.ErrDBUnavailable) {
				t.Fatalf("got %v, want apperr.ErrDBUnavailable", err)
			}
		})
	}
}
