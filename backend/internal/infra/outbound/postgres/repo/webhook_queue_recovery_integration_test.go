package repo

import (
	"context"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"testing"
	"time"
)

func TestWebhookQueue_ExpiredLeaseDropsStaleSameType(t *testing.T) {
	for _, event := range []string{"sms:status", "device:info_updated"} {
		t.Run(event, func(t *testing.T) {
			f := newWHFixture(t, nil)
			h := f.hook([]string{event}, true)
			id := uuid.New()
			f.enqueue(event, id, `{"v":1}`)
			old := f.claim()
			whNeed(t, len(old) == 1, "old claim")
			f.enqueue(event, id, `{"v":2}`)
			newID := f.onlyID(h, id, event)
			f.expire(old[0].ID)
			fresh := f.claim()
			whNeed(t, len(fresh) == 1 && fresh[0].ID == newID && fresh[0].Attempts == 1, "expired event not replaced by pending version")
			whNeed(t, f.count(`SELECT count(*) FROM webhook_deliveries WHERE id=$1`, old[0].ID) == 0, "stale row remains")
			f.complete(old, true, 0)
			whNeed(t, f.count(`SELECT count(*) FROM webhook_deliveries WHERE id=$1 AND delivered_at IS NULL AND lease_token=$2`, newID, fresh[0].Token) == 1, "late result changed fresh event")
		})
	}
}
func TestWebhookQueue_ExpiredLeaseWithoutNewVersionReclaimsAndFences(t *testing.T) {
	f := newWHFixture(t, nil)
	f.hook([]string{"sms:status"}, true)
	id := uuid.New()
	f.enqueue("sms:status", id, `{}`)
	first := f.claim()
	f.expire(first[0].ID)
	second := f.claim()
	whNeed(t, len(second) == 1 && second[0].ID == first[0].ID && second[0].Token != first[0].Token && second[0].Attempts == 2, "reclaim metadata wrong")
	f.complete(first, true, 0)
	whNeed(t, f.count(`SELECT count(*) FROM webhooks WHERE last_attempt_at IS NOT NULL`) == 0, "stale owner touched webhook last attempt")
	whNeed(t, f.count(`SELECT count(*) FROM webhook_deliveries WHERE delivered_at IS NOT NULL`) == 0, "old owner accepted")
	f.complete(second, true, 0)
	whNeed(t, f.count(`SELECT count(*) FROM webhook_deliveries WHERE delivered_at IS NOT NULL AND lease_token IS NULL`) == 1, "current owner failed to complete")
}
func TestWebhookQueue_FifthLostAttemptTerminatesAndUnblocks(t *testing.T) {
	f := newWHFixture(t, nil)
	h := f.hook([]string{"sms:created", "sms:status"}, true)
	id := uuid.New()
	firstID := f.raw(h, id, "sms:created", whPast())
	f.exec(`UPDATE webhook_deliveries SET attempts=4 WHERE id=$1`, firstID)
	first := f.claim()
	whNeed(t, len(first) == 1 && first[0].Attempts == 5, "fifth claim")
	f.raw(h, id, "sms:status", whPast().Add(time.Second))
	f.expire(firstID)
	next := f.claim()
	whNeed(t, len(next) == 1 && next[0].Event == "sms:status", "lost final attempt blocks next event")
	whNeed(t, f.count(`SELECT count(*) FROM webhook_deliveries WHERE id=$1 AND attempts=5 AND failed_at IS NOT NULL`, firstID) == 1, "fifth lost attempt not finalised")
}
func TestWebhookQueue_FifthHTTPFailureAndMixedBudgets(t *testing.T) {
	f := newWHFixture(t, nil)
	h := f.hook([]string{"sms:created", "sms:status"}, true)
	id := uuid.New()
	first := f.raw(h, id, "sms:created", whPast())
	f.raw(h, id, "sms:status", whPast().Add(time.Second))
	f.exec(`UPDATE webhook_deliveries SET attempts=4 WHERE id=$1`, first)
	packet := f.claim()
	whNeed(t, len(packet) == 2, "mixed-budget packet")
	results := []entity.WebhookDeliveryResult{}
	code := int32(503)
	for _, d := range packet {
		results = append(results, entity.WebhookDeliveryResult{Delivery: d, Status: &code, RetryIn: 5 * time.Second})
	}
	if err := f.queue().Complete(context.Background(), results); err != nil {
		t.Fatal(err)
	}
	whNeed(t, f.count(`SELECT count(*) FROM webhook_deliveries WHERE id=$1 AND failed_at IS NOT NULL`, first) == 1, "old event must give up")
	whNeed(t, f.count(`SELECT count(*) FROM webhook_deliveries WHERE event='sms:status' AND attempts=1 AND failed_at IS NULL AND next_attempt_at>clock_timestamp() AND lease_token IS NULL`) == 1, "new event lost retry")
}
func TestWebhookQueue_GroupResultIsAtomicIfOneTokenChanged(t *testing.T) {
	f := newWHFixture(t, nil)
	h := f.hook([]string{"sms:created", "sms:status"}, true)
	id := uuid.New()
	at := whPast()
	f.raw(h, id, "sms:created", at)
	f.raw(h, id, "sms:status", at.Add(time.Second))
	rows := f.claim()
	whNeed(t, len(rows) == 2, "claim group")
	f.exec(`UPDATE webhook_deliveries SET lease_token=$2 WHERE id=$1`, rows[1].ID, uuid.New())
	f.complete(rows, true, 0)
	whNeed(t, f.count(`SELECT count(*) FROM webhook_deliveries WHERE delivered_at IS NOT NULL`) == 0, "partially accepted stale group")
}
func TestWebhookQueue_BackoffAndCreateAtPersist(t *testing.T) {
	f := newWHFixture(t, nil)
	f.hook([]string{"sms:status"}, true)
	id := uuid.New()
	f.enqueue("sms:status", id, `{}`)
	rows := f.claim()
	var before time.Time
	if err := f.db.QueryRow(`SELECT clock_timestamp()`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	f.complete(rows, false, 5*time.Second)
	var at, next time.Time
	var attempts int
	var token uuid.NullUUID
	if err := f.db.QueryRow(`SELECT create_at,next_attempt_at,attempts,lease_token FROM webhook_deliveries WHERE id=$1`, rows[0].ID).Scan(&at, &next, &attempts, &token); err != nil {
		t.Fatal(err)
	}
	whNeed(t, at.Equal(rows[0].CreateAt) && attempts == 1 && !token.Valid, "retry changed event or retained owner")
	var after time.Time
	if err := f.db.QueryRow(`SELECT clock_timestamp()`).Scan(&after); err != nil {
		t.Fatal(err)
	}
	whNeed(t, !next.Before(before.Add(5*time.Second)) && !next.After(after.Add(5*time.Second)), "backoff not relative to completion")
}
