package repo

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/google/uuid"
)

func TestWebhookRepo_UpdateEventsPreservesFieldsAndOwnership(t *testing.T) {
	q, tx := newTestTx(t)
	ctx := context.Background()
	owner := seedUser(t, q)
	foreign := seedUser(t, q)
	id := seedWebhook(t, q, owner, "https://edit.example.com/hook", []string{"sms:created"}, false)
	if _, err := tx.ExecContext(ctx, `UPDATE webhooks SET last_status_code=503,last_attempt_at=NOW() WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	repo := NewWebhookRepo(tx)
	before, err := repo.FindAllByUserID(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	events := []string{"sms:received", "device:delete"}
	updated, err := repo.UpdateEvents(ctx, id, owner, events)
	if err != nil {
		t.Fatal(err)
	}
	want := *before[0]
	want.Events = events
	if !reflect.DeepEqual(updated, &want) {
		t.Fatalf("updated=%+v want=%+v", updated, &want)
	}
	for _, tc := range []struct {
		name       string
		id, userID uuid.UUID
	}{
		{"foreign", id, foreign}, {"missing", uuid.New(), owner},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := repo.UpdateEvents(ctx, tc.id, tc.userID, []string{"sms:deleted"}); !errors.Is(err, apperr.ErrWebhookNotFound) {
				t.Fatalf("error=%v", err)
			}
		})
	}
	after, err := repo.FindAllByUserID(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(after[0], updated) {
		t.Fatalf("foreign update changed webhook: %+v", after[0])
	}
}
