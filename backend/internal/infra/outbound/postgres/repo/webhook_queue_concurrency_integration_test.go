package repo

import (
	"context"
	"database/sql"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"testing"
	"time"
)

func TestWebhookQueue_MultipleInstancesNeverLeaseEntityTwice(t *testing.T) {
	f := newWHFixture(t, nil)
	h := f.hook([]string{"sms:created", "sms:status"}, true)
	at := whPast()
	for i := 0; i < 40; i++ {
		id := uuid.New()
		f.raw(h, id, "sms:created", at.Add(time.Duration(i)*time.Second))
		f.raw(h, id, "sms:status", at.Add(time.Duration(i)*time.Second+time.Microsecond))
	}
	type outcome struct {
		rows []entity.WebhookDelivery
		err  error
	}
	start := make(chan struct{})
	out := make(chan outcome, 8)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for i := 0; i < 8; i++ {
		go func() { <-start; rows, err := f.queue().Claim(ctx, 20); out <- outcome{rows, err} }()
	}
	close(start)
	owners := map[uuid.UUID]uuid.UUID{}
	deliveries := map[uuid.UUID]bool{}
	for i := 0; i < 8; i++ {
		result := <-out
		if result.err != nil {
			t.Fatal(result.err)
		}
		whNeed(t, len(result.rows) <= 20, "packet exceeded limit")
		for _, d := range result.rows {
			whNeed(t, !deliveries[d.ID], "same delivery leased twice: %s", d.ID)
			deliveries[d.ID] = true
			if token, found := owners[d.EntityID]; found {
				whNeed(t, token == d.Token, "entity leased by different owners")
			}
			owners[d.EntityID] = d.Token
		}
	}
	whNeed(t, len(deliveries) > 0, "no progress")
}
func TestWebhookQueue_BusyAdvisorySkippedThenReleased(t *testing.T) {
	for _, end := range []string{"commit", "rollback"} {
		t.Run(end, func(t *testing.T) {
			f := newWHFixture(t, nil)
			h := f.hook([]string{"sms:status"}, true)
			id := uuid.New()
			f.enqueue("sms:status", id, `{}`)
			lock, err := f.db.Begin()
			if err != nil {
				t.Fatal(err)
			}
			defer lock.Rollback()
			if _, err = lock.Exec(`SELECT pg_advisory_xact_lock(webhook_group_key($1,'sms',$2))`, h, id); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			rows, err := f.queue().Claim(ctx, 20)
			whNeed(t, err == nil && len(rows) == 0, "claim waited instead of skipping: %v", err)
			if end == "commit" {
				err = lock.Commit()
			} else {
				err = lock.Rollback()
			}
			if err != nil {
				t.Fatal(err)
			}
			whNeed(t, len(f.claim()) == 1, "advisory lock did not release after %s", end)
		})
	}
}
func TestWebhookQueue_EnqueueWaitsForGroupLockThenPreservesLease(t *testing.T) {
	f := newWHFixture(t, nil)
	h := f.hook([]string{"sms:status"}, true)
	id := uuid.New()
	f.enqueue("sms:status", id, `{"v":1}`)
	current := f.claim()
	whNeed(t, len(current) == 1, "claim initial version")
	lock, err := f.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback()
	if _, err = lock.Exec(`SELECT pg_advisory_xact_lock(webhook_group_key($1,'sms',$2))`, h, id); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	conn, err := f.db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var pid int
	if err = conn.QueryRowContext(ctx, `SELECT pg_backend_pid()`).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, e := conn.ExecContext(ctx, `SELECT enqueue_webhook_event($1,'sms',$2,'sms:status','{"v":2}')`, f.owner, id)
		done <- e
	}()
	// Synchronise against PostgreSQL lock state, not an assumed sleep duration.
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
wait:
	for {
		var waiting bool
		if err = f.db.QueryRowContext(ctx, `SELECT COALESCE(wait_event='advisory',false) FROM pg_stat_activity WHERE pid=$1`, pid).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			break wait
		}
		select {
		case e := <-done:
			t.Fatalf("enqueue did not wait: %v", e)
		case <-ctx.Done():
			t.Fatal("enqueue lock wait not observed")
		case <-ticker.C:
		}
	}
	if err = lock.Commit(); err != nil {
		t.Fatal(err)
	}
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	whNeed(t, f.count(`SELECT count(*) FROM webhook_deliveries WHERE id=$1 AND lease_token=$2 AND payload->>'v'='1'`, current[0].ID, current[0].Token) == 1, "enqueue modified sending version")
	whNeed(t, f.count(`SELECT count(*) FROM webhook_deliveries WHERE entity_id=$1 AND lease_token IS NULL`, id) == 1, "next version missing")
}
func TestWebhookQueue_ClaimRollbackDoesNotConsumeAttempt(t *testing.T) {
	f := newWHFixture(t, nil)
	f.hook([]string{"sms:status"}, true)
	id := uuid.New()
	f.enqueue("sms:status", id, `{}`)
	tx, err := f.db.BeginTx(context.Background(), &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var count int
	if err = tx.QueryRow(`SELECT cardinality(claim_webhook_packet(20))`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	whNeed(t, count == 1, "transaction did not claim fixture")
	if err = tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	rows := f.claim()
	whNeed(t, len(rows) == 1 && rows[0].Attempts == 1, "rolled back claim consumed attempts")
}

func TestWebhookQueue_ClaimReleasesAdvisoryButKeepsDatabaseLease(t *testing.T) {
	f := newWHFixture(t, nil)
	h := f.hook([]string{"sms:status"}, true)
	id := uuid.New()
	f.enqueue("sms:status", id, `{}`)
	rows := f.claim()
	whNeed(t, len(rows) == 1, "claim fixture")
	var acquired bool
	if err := f.db.QueryRow(`SELECT pg_try_advisory_xact_lock(webhook_group_key($1,'sms',$2))`, h, id).Scan(&acquired); err != nil {
		t.Fatal(err)
	}
	whNeed(t, acquired, "advisory lock leaked beyond claim transaction")
	whNeed(t, len(f.claim()) == 0, "database lease did not protect entity after advisory release")
}
