package repo

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
)

// Воркер разбирает очередь через голые sqlc-запросы (WebhookDeliveryRepo —
// тонкая обёртка над ними, без своей логики), поэтому именно эти запросы и
// проверяются на живой базе — как и постановка в очередь в
// webhook_enqueue_integration_test.go.
func TestWebhookDeliveryQueries_ClaimReschedulesAndCompletes(t *testing.T) {
	q, tx := newTestTx(t)
	ctx := context.Background()

	userID := seedUser(t, q)
	webhookID := seedWebhook(t, q, userID, "https://d.example.com/h", []string{"sms:created"}, true)

	if err := q.EnqueueWebhookDeliveries(ctx, sqlcdb.EnqueueWebhookDeliveriesParams{
		UserID: userID, Event: "sms:created", Payload: []byte(`{"id":"x"}`),
	}); err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	// Claim инкрементирует attempts и отдаёт денормализованные webhook_id/user_id/url.
	claimed, err := q.ClaimWebhookDeliveries(ctx, 10)
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	if len(claimed) != 1 {
		t.Fatalf("want 1 claimable delivery, got %d", len(claimed))
	}
	d := claimed[0]
	if d.WebhookID != webhookID || d.UserID != userID || d.Url != "https://d.example.com/h" {
		t.Fatalf("claimed row denormalized wrong: %+v", d)
	}
	if d.Attempts != 1 {
		t.Fatalf("claim must increment attempts, got %d", d.Attempts)
	}

	// Reschedule должен реально сдвинуть next_attempt_at на retry_in вперёд — это
	// именно то место, где голый int64-параметр для interval падает на живой базе
	// (pgx не кодирует его), а time.Duration — кодируется.
	status := int32(503)
	retryIn := 5 * time.Minute
	if err := q.RescheduleWebhookDelivery(ctx, sqlcdb.RescheduleWebhookDeliveryParams{
		ID:             d.ID,
		LastStatusCode: sql.NullInt32{Int32: status, Valid: true},
		RetryIn:        retryIn,
		GiveUp:         false,
	}); err != nil {
		t.Fatalf("reschedule: %v", err)
	}

	var nextAttemptAt time.Time
	var failedAt sql.NullTime
	var lastStatus sql.NullInt32
	if err := tx.QueryRow(
		`SELECT next_attempt_at, failed_at, last_status_code FROM webhook_deliveries WHERE id = $1`, d.ID,
	).Scan(&nextAttemptAt, &failedAt, &lastStatus); err != nil {
		t.Fatalf("read back delivery: %v", err)
	}
	if delta := time.Until(nextAttemptAt); delta < 4*time.Minute || delta > 6*time.Minute {
		t.Fatalf("next_attempt_at not pushed by ~5m, delta=%v", delta)
	}
	if failedAt.Valid {
		t.Fatal("giveUp=false must not set failed_at")
	}
	if !lastStatus.Valid || lastStatus.Int32 != status {
		t.Fatalf("last_status_code=%v, want %d", lastStatus, status)
	}

	// Пока next_attempt_at в будущем, воркер не должен снова забрать эту строку.
	if pending, err := q.ClaimWebhookDeliveries(ctx, 10); err != nil || len(pending) != 0 {
		t.Fatalf("rescheduled delivery must not be claimable yet: rows=%d err=%v", len(pending), err)
	}

	// Пятая (по счёту в этом тесте — просто "финальная") попытка: giveUp=true ставит failed_at.
	if err := q.RescheduleWebhookDelivery(ctx, sqlcdb.RescheduleWebhookDeliveryParams{
		ID: d.ID, LastStatusCode: sql.NullInt32{Int32: status, Valid: true}, RetryIn: 0, GiveUp: true,
	}); err != nil {
		t.Fatalf("reschedule give up: %v", err)
	}
	if err := tx.QueryRow(`SELECT failed_at FROM webhook_deliveries WHERE id = $1`, d.ID).Scan(&failedAt); err != nil {
		t.Fatalf("read back failed_at: %v", err)
	}
	if !failedAt.Valid {
		t.Fatal("giveUp=true must set failed_at")
	}

	// MarkDone — на новой доставке, чтобы не зависеть от той, что уже провалена.
	if err := q.EnqueueWebhookDeliveries(ctx, sqlcdb.EnqueueWebhookDeliveriesParams{
		UserID: userID, Event: "sms:created", Payload: []byte(`{"id":"y"}`),
	}); err != nil {
		t.Fatalf("enqueue second: %v", err)
	}
	second, err := q.ClaimWebhookDeliveries(ctx, 10)
	if err != nil || len(second) != 1 {
		t.Fatalf("claim second: rows=%d err=%v", len(second), err)
	}
	okStatus := int32(200)
	if err := q.MarkWebhookDeliveryDone(ctx, sqlcdb.MarkWebhookDeliveryDoneParams{
		ID: second[0].ID, LastStatusCode: sql.NullInt32{Int32: okStatus, Valid: true},
	}); err != nil {
		t.Fatalf("mark done: %v", err)
	}
	var deliveredAt sql.NullTime
	if err := tx.QueryRow(`SELECT delivered_at FROM webhook_deliveries WHERE id = $1`, second[0].ID).Scan(&deliveredAt); err != nil {
		t.Fatalf("read back delivered_at: %v", err)
	}
	if !deliveredAt.Valid {
		t.Fatal("MarkDone must set delivered_at")
	}

	// TouchWebhookLastDelivery — колонка «Последняя доставка» на строке вебхука.
	if err := q.TouchWebhookLastDelivery(ctx, sqlcdb.TouchWebhookLastDeliveryParams{
		ID: webhookID, LastStatusCode: sql.NullInt32{Int32: okStatus, Valid: true},
	}); err != nil {
		t.Fatalf("touch webhook: %v", err)
	}
	var w struct {
		LastStatusCode sql.NullInt32
		LastAttemptAt  sql.NullTime
	}
	if err := tx.QueryRow(
		`SELECT last_status_code, last_attempt_at FROM webhooks WHERE id = $1`, webhookID,
	).Scan(&w.LastStatusCode, &w.LastAttemptAt); err != nil {
		t.Fatalf("read back webhook: %v", err)
	}
	if !w.LastStatusCode.Valid || w.LastStatusCode.Int32 != okStatus || !w.LastAttemptAt.Valid {
		t.Fatalf("webhook last delivery not touched: %+v", w)
	}
}

// Захват строки — аренда на время доставки: пока по ней идёт POST (до 10 секунд),
// никакой другой инстанс не должен увидеть её свободной.
func TestClaimWebhookDeliveries_LeasesClaimedRow(t *testing.T) {
	q, _ := newTestTx(t)
	ctx := context.Background()

	userID := seedUser(t, q)
	seedWebhook(t, q, userID, "https://lease.example.com/h", []string{"sms:status"}, true)
	if err := q.EnqueueWebhookDeliveries(ctx, sqlcdb.EnqueueWebhookDeliveriesParams{
		UserID: userID, Event: "sms:status", Payload: []byte(`{"id":"x"}`),
	}); err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	// Считаем только свои строки: Claim берёт из очереди целиком, без фильтра по
	// пользователю, и тест не должен зависеть от того, что ещё лежит в базе.
	claimOurs := func() int {
		t.Helper()
		rows, err := q.ClaimWebhookDeliveries(ctx, 100)
		if err != nil {
			t.Fatalf("claim: %v", err)
		}
		n := 0
		for _, r := range rows {
			if r.UserID == userID {
				n++
			}
		}
		return n
	}

	if got := claimOurs(); got != 1 {
		t.Fatalf("want our delivery claimed once, got %d", got)
	}
	if got := claimOurs(); got != 0 {
		t.Fatalf("claimed row must stay leased until the attempt finishes, got %d", got)
	}
}
