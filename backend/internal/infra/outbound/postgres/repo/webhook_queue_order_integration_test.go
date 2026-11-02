package repo

import (
	"context"
	"fmt"
	"github.com/google/uuid"
	"testing"
	"time"
)

func TestWebhookQueue_SameTimePriorityAndDateFirst(t *testing.T) {
	cases := []struct {
		kind         string
		events, want []string
	}{
		{"sms", []string{"sms:deleted", "sms:status", "sms:created"}, []string{"sms:created", "sms:status", "sms:deleted"}},
		{"sms", []string{"sms:deleted", "sms:status", "sms:received"}, []string{"sms:received", "sms:status", "sms:deleted"}},
		{"device", []string{"device:deleted", "device:info_updated", "device:register"}, []string{"device:register", "device:info_updated", "device:deleted"}},
	}
	for _, tc := range cases {
		t.Run(tc.want[0], func(t *testing.T) {
			f := newWHFixture(t, nil)
			h := f.hook(tc.events, true)
			id := uuid.New()
			at := whPast()
			for _, ev := range tc.events {
				f.raw(h, id, ev, at)
			}
			rows := f.claim()
			whNeed(t, len(rows) == len(tc.want), "missing group events")
			for i, want := range tc.want {
				whNeed(t, rows[i].Event == want, "position %d got %s want %s", i, rows[i].Event, want)
			}
		})
	}
	t.Run("date_before_priority", func(t *testing.T) {
		f := newWHFixture(t, nil)
		h := f.hook([]string{"device:register", "device:deleted"}, true)
		id := uuid.New()
		at := whPast()
		f.raw(h, id, "device:register", at.Add(time.Second))
		f.raw(h, id, "device:deleted", at)
		rows := f.claim()
		whNeed(t, len(rows) == 2 && rows[0].Event == "device:deleted", "priority must not override date")
	})
	t.Run("created_received_equal_rank", func(t *testing.T) {
		f := newWHFixture(t, nil)
		whNeed(t, f.count(`SELECT webhook_event_priority('sms:created')-webhook_event_priority('sms:received')`) == 0, "creation causes should have equal rank")
	})
}
func TestWebhookQueue_FutureHeadAndActiveLeaseBlockWholeEntity(t *testing.T) {
	for _, state := range []string{"backoff", "lease"} {
		t.Run(state, func(t *testing.T) {
			f := newWHFixture(t, nil)
			h := f.hook([]string{"sms:created", "sms:status"}, true)
			id := uuid.New()
			at := whPast()
			first := f.raw(h, id, "sms:created", at)
			if state == "lease" {
				whNeed(t, len(f.claim()) == 1, "claim head")
			} else {
				f.exec(`UPDATE webhook_deliveries SET next_attempt_at=clock_timestamp()+interval '5 minutes' WHERE id=$1`, first)
			}
			f.raw(h, id, "sms:status", at.Add(time.Second))
			other := uuid.New()
			f.raw(h, other, "sms:created", at.Add(2*time.Second))
			rows := f.claim()
			whNeed(t, len(rows) == 1 && rows[0].EntityID == other, "head protection must not block other entities")
		})
	}
}
func TestWebhookQueue_PacketGroupsAndSelectedOnlyLease(t *testing.T) {
	f := newWHFixture(t, nil)
	h := f.hook([]string{"sms:created"}, true)
	at := whPast()
	entities := []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
	sizes := []int{8, 5, 9}
	// Synthetic distinct types exercise a future large group without violating
	// one-pending-event-per-type. They are fixtures, not supported API events.
	for i, id := range entities {
		for j := 0; j < sizes[i]; j++ {
			f.raw(h, id, fmt.Sprintf("sms:fixture_%02d", j), at.Add(time.Duration(i*30+j)*time.Second))
		}
	}
	rows := f.claim()
	whNeed(t, len(rows) == 13, "latest overflowing group must stay whole: got %d", len(rows))
	whNeed(t, f.count(`SELECT count(*) FROM webhook_deliveries WHERE entity_id=$1 AND lease_token IS NULL AND attempts=0`, entities[2]) == 9, "excluded rows were leased or charged attempts")
	for _, d := range rows {
		whNeed(t, d.WebhookID == h && d.Token != uuid.Nil && d.Attempts == 1, "claim metadata incorrect")
	}
}
func TestWebhookQueue_PacketNeverMixesWebhooksAndSameEntityIsIndependent(t *testing.T) {
	f := newWHFixture(t, nil)
	a := f.hook([]string{"sms:status"}, true)
	b := f.hook([]string{"sms:status"}, true)
	id := uuid.New()
	f.raw(a, id, "sms:status", whPast())
	f.raw(b, id, "sms:status", whPast().Add(time.Second))
	first := f.claim()
	second := f.claim()
	whNeed(t, len(first) == 1 && len(second) == 1 && first[0].WebhookID != second[0].WebhookID, "webhook groups mixed or incorrectly blocked")
}

func TestWebhookQueue_EntityOverTwentyContinuesAfterCompletion(t *testing.T) {
	f := newWHFixture(t, nil)
	h := f.hook([]string{"sms:created"}, true)
	id := uuid.New()
	at := whPast()
	for i := 0; i < 25; i++ {
		f.raw(h, id, fmt.Sprintf("sms:fixture_%02d", i), at.Add(time.Duration(i)*time.Second))
	}
	first := f.claim()
	whNeed(t, len(first) == 20, "first part must contain 20")
	whNeed(t, len(f.claim()) == 0, "tail bypassed active prefix")
	f.complete(first, true, 0)
	second := f.claim()
	whNeed(t, len(second) == 5, "tail must contain remaining 5")
	whNeed(t, second[0].CreateAt.After(first[19].CreateAt), "tail lost order")
}

func TestWebhookQueue_ClaimUsesConfiguredSizeAboveTwenty(t *testing.T) {
	f := newWHFixture(t, nil)
	h := f.hook([]string{"sms:created"}, true)
	id := uuid.New()
	for i := 0; i < 35; i++ {
		f.raw(h, id, fmt.Sprintf("sms:fixture_%02d", i), whPast().Add(time.Duration(i)*time.Second))
	}
	rows, err := f.queue().Claim(context.Background(), 30)
	if err != nil {
		t.Fatal(err)
	}
	whNeed(t, len(rows) == 30, "expected 30 events, got %d", len(rows))
}

func TestWebhookQueue_RetryCanIncludeNewEventsWithoutChangingOldID(t *testing.T) {
	f := newWHFixture(t, nil)
	f.hook([]string{"sms:created", "sms:status"}, true)
	id := uuid.New()
	f.enqueue("sms:created", id, `{}`)
	old := f.claim()
	whNeed(t, len(old) == 1, "first claim")
	f.complete(old, false, 5*time.Second)
	f.enqueue("sms:status", id, `{"status":"delivered"}`)
	whNeed(t, len(f.claim()) == 0, "new event bypassed backoff")
	f.expire(old[0].ID)
	next := f.claim()
	whNeed(t, len(next) == 2 && next[0].ID == old[0].ID && next[0].CreateAt.Equal(old[0].CreateAt), "retry did not retain old event and append new event")
	whNeed(t, next[0].Attempts == 2 && next[1].Attempts == 1, "new event inherited old attempt budget")
}
