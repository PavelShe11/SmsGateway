package repo

import (
	"github.com/google/uuid"
	"testing"
	"time"
)

func TestWebhookEventEditing_PreservesPendingAndRetryDeliveries(t *testing.T) {
	for _, retry := range []bool{false, true} {
		name := "pending"
		if retry {
			name = "retry"
		}
		t.Run(name, func(t *testing.T) {
			f := newWHFixture(t, nil)
			h := f.hook([]string{"sms:received"}, true)
			id := uuid.New()
			f.enqueue("sms:received", id, `{"status":"received"}`)
			oldID := f.onlyID(h, id, "sms:received")
			if retry {
				rows := f.claim()
				whNeed(t, len(rows) == 1, "claim before edit")
				f.complete(rows, false, 5*time.Second)
				f.expire(oldID)
			}
			f.exec(`UPDATE webhooks SET events=ARRAY['sms:created']::text[] WHERE id=$1`, h)
			f.enqueue("sms:received", uuid.New(), `{"status":"received"}`)
			rows := f.claim()
			wantAttempts := int32(1)
			if retry {
				wantAttempts = 2
			}
			whNeed(t, len(rows) == 1 && rows[0].ID == oldID && rows[0].Attempts == wantAttempts, "edit lost previous event or queued excluded event")
		})
	}
}
func TestWebhookEventEditing_StatusSupersedingStillRemovesExcludedEvent(t *testing.T) {
	f := newWHFixture(t, nil)
	h := f.hook([]string{"sms:status"}, true)
	id := uuid.New()
	f.enqueue("sms:status", id, `{"status":"sent"}`)
	f.exec(`UPDATE webhooks SET events=ARRAY['sms:received']::text[] WHERE id=$1`, h)
	whNeed(t, f.count(`SELECT count(*) FROM webhook_deliveries`) == 1, "edit should preserve existing event")
	f.enqueue("sms:status", id, `{"status":"delivered"}`)
	whNeed(t, f.count(`SELECT count(*) FROM webhook_deliveries`) == 0, "excluded event should be removed by superseding update")
}
