package repo

import (
	"github.com/google/uuid"
	"testing"
)

func TestWebhookQueue_UnsentDeviceLifecycleCancelsInSQL(t *testing.T) {
	f := newWHBaseFixture(t, []string{"000045_webhook_delivery_groups.up.sql", "000046_webhook_enqueue_groups.up.sql"}, nil)
	f.hook([]string{"device:register", "device:info_updated", "device:deleted"}, true)
	id := uuid.New()
	f.enqueue("device:register", id, `{}`)
	f.enqueue("device:info_updated", id, `{}`)
	f.enqueue("device:deleted", id, `{}`)
	whNeed(t, f.count(`SELECT count(*) FROM webhook_deliveries`) == 0, "unseen device lifecycle should cancel")
}
func TestWebhookQueue_SQLPendingStatusKeepsLatestAndCreation(t *testing.T) {
	f := newWHBaseFixture(t, []string{"000045_webhook_delivery_groups.up.sql", "000046_webhook_enqueue_groups.up.sql"}, nil)
	f.hook([]string{"sms:created", "sms:status"}, true)
	id := uuid.New()
	f.enqueue("sms:created", id, `{}`)
	f.enqueue("sms:status", id, `{"status":"sent"}`)
	f.enqueue("sms:status", id, `{"status":"delivered"}`)
	whNeed(t, f.count(`SELECT count(*) FROM webhook_deliveries WHERE event='sms:status' AND payload->>'status'='delivered'`) == 1, "latest status not kept")
	whNeed(t, f.count(`SELECT count(*) FROM webhook_deliveries WHERE event='sms:created'`) == 1, "creation should not be superseded by status")
}
