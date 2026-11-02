package repo

import (
	"github.com/google/uuid"
	"testing"
)

func TestWebhookQueue_ClaimSQL(t *testing.T) {
	f := newWHBaseFixture(t, []string{"000045_webhook_delivery_groups.up.sql", "000046_webhook_enqueue_groups.up.sql"}, nil)
	applyWHMigration(t, f.db, "000047_webhook_claim_groups.up.sql")
	h := f.hook([]string{"sms:created"}, true)
	f.raw(h, uuid.New(), "sms:created", whPast())
	whNeed(t, f.count(`SELECT cardinality(claim_webhook_packet(20))`) == 1, "claim failed")
}
