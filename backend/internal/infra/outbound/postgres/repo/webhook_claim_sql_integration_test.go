package repo

import (
	"github.com/google/uuid"
	"testing"
)

func TestWebhookQueue_ClaimSQL(t *testing.T) {
	f := newWHFixture(t)
	h := f.hook([]string{"sms:created"}, true)
	f.raw(h, uuid.New(), "sms:created", whPast())
	whNeed(t, f.count(`SELECT cardinality(claim_webhook_packet(20))`) == 1, "claim failed")
}
