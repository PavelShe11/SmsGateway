package repo

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/google/uuid"
)

// insertSmsTimed кладёт SMS с заданным статусом и временами; processing и sent = nil — статус не пройден.
func insertSmsTimed(t *testing.T, tx *sql.Tx, userID uuid.UUID, direction, status string, created, updated time.Time, processing, sent *time.Time) {
	t.Helper()
	if _, err := tx.Exec(
		`INSERT INTO sms (user_id, message, correspondent_phone_number, direction, status, created_at, updated_at, processing_at, sent_at)
		 VALUES ($1, 'm', '+70000000000', $2, $3, $4, $5, $6, $7)`,
		userID, direction, status, created, updated, processing, sent,
	); err != nil {
		t.Fatalf("insert %s sms: %v", status, err)
	}
}

// «Сейчас» от периода не зависит; «вошло» считается по времени входа в статус, а не по
// created_at — SMS, созданная позавчера и отправленная час назад, попадает в sent за 24h.
// Входящие в исходящие не попадают (их считает CountIncomingForPeriod), чужие SMS не видны.
func TestCountOutgoingForPeriod(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	otherUserID := insertUser(t, tx)

	now := time.Now().UTC()
	// Отступы в часах, а не минутах: created_at и updated_at без часового пояса, и зона сессии
	// не должна перебросить строку через границу периода.
	old, recent := now.Add(-48*time.Hour), now.Add(-time.Hour)

	insertSmsTimed(t, tx, userID, "outgoing", "pending", old, old, nil, nil)
	insertSmsTimed(t, tx, userID, "outgoing", "pending", recent, recent, nil, nil)
	insertSmsTimed(t, tx, userID, "outgoing", "processing", old, recent, &recent, nil)
	insertSmsTimed(t, tx, userID, "outgoing", "sent", old, recent, &old, &recent)
	insertSmsTimed(t, tx, userID, "outgoing", "delivered", recent, recent, &recent, &recent)
	insertSmsTimed(t, tx, userID, "outgoing", "delivered", old, old, &old, &old)
	insertSmsTimed(t, tx, userID, "outgoing", "canceled", old, recent, nil, nil)
	insertSmsTimed(t, tx, userID, "incoming", "received", recent, recent, nil, nil)
	insertSmsTimed(t, tx, otherUserID, "outgoing", "delivered", recent, recent, &recent, &recent)

	count := func(since time.Time) sqlcdb.CountOutgoingForPeriodRow {
		t.Helper()
		row, err := q.CountOutgoingForPeriod(context.Background(), sqlcdb.CountOutgoingForPeriodParams{Since: since, UserID: userID})
		if err != nil {
			t.Fatalf("get dashboard counters: %v", err)
		}
		return row
	}

	wantDay := sqlcdb.CountOutgoingForPeriodRow{
		PendingNow: 2, ProcessingNow: 1, SentNow: 1,
		PendingPassed: 2, ProcessingPassed: 2, SentPassed: 2,
		Canceled: 1, Delivered: 1,
	}
	if got := count(now.Add(-24 * time.Hour)); got != wantDay {
		t.Fatalf("24h counters:\n got  %+v\n want %+v", got, wantDay)
	}

	wantAll := sqlcdb.CountOutgoingForPeriodRow{
		PendingNow: 2, ProcessingNow: 1, SentNow: 1,
		PendingPassed: 7, ProcessingPassed: 4, SentPassed: 3,
		Canceled: 1, Delivered: 2,
	}
	if got := count(time.Time{}); got != wantAll {
		t.Fatalf("all-time counters:\n got  %+v\n want %+v", got, wantAll)
	}

	// Входящие считаются отдельным запросом: исходящие и чужие SMS в них не попадают.
	insertSmsTimed(t, tx, userID, "incoming", "received", old, old, nil, nil)
	incoming := func(since time.Time) int64 {
		t.Helper()
		n, err := q.CountIncomingForPeriod(context.Background(), sqlcdb.CountIncomingForPeriodParams{UserID: userID, Since: since})
		if err != nil {
			t.Fatalf("count incoming: %v", err)
		}
		return n
	}
	if got := incoming(now.Add(-24 * time.Hour)); got != 1 {
		t.Fatalf("incoming 24h = %d, want 1", got)
	}
	if got := incoming(time.Time{}); got != 2 {
		t.Fatalf("incoming all-time = %d, want 2", got)
	}
}
