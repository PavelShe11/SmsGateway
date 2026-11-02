package repo

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/google/uuid"
)

func readEntryTimes(t *testing.T, tx *sql.Tx, smsID uuid.UUID) (processingAt, sentAt *time.Time) {
	t.Helper()
	if err := tx.QueryRow(`SELECT processing_at, sent_at FROM sms WHERE id = $1`, smsID).Scan(&processingAt, &sentAt); err != nil {
		t.Fatalf("read entry times: %v", err)
	}
	return processingAt, sentAt
}

// Прыжок pending → delivered заполняет и пропущенные processing_at и sent_at: SMS через них прошла.
func TestUpdateSmsStatus_JumpFillsSkippedEntryTimes(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	smsID := insertPendingSms(t, tx, userID, nil, nil, nil)

	if _, err := q.UpdateSmsStatus(context.Background(), sqlcdb.UpdateSmsStatusParams{
		Status: "delivered", ID: smsID, UserID: userID,
	}); err != nil {
		t.Fatalf("update status: %v", err)
	}
	if processingAt, sentAt := readEntryTimes(t, tx, smsID); processingAt == nil || sentAt == nil {
		t.Fatalf("jump to delivered must fill skipped entry times, processing_at=%v sent_at=%v", processingAt, sentAt)
	}
}

// Отмена из pending через processing и sent не проходит — обе колонки остаются пустыми.
func TestUpdateSmsStatus_CancelLeavesEntryTimesEmpty(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	smsID := insertPendingSms(t, tx, userID, nil, nil, nil)

	if _, err := q.UpdateSmsStatus(context.Background(), sqlcdb.UpdateSmsStatusParams{
		Status: "canceled", ID: smsID, UserID: userID,
	}); err != nil {
		t.Fatalf("update status: %v", err)
	}
	if processingAt, sentAt := readEntryTimes(t, tx, smsID); processingAt != nil || sentAt != nil {
		t.Fatalf("canceled sms never passed processing or sent, processing_at=%v sent_at=%v", processingAt, sentAt)
	}
}

// Следующий отчёт устройства не перезаписывает уже стоящее время входа: processing_at
// остаётся временем первого отчёта, а sent_at ставится.
func TestUpdateSmsDeviceTook_KeepsEarlierEntryTime(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userID)
	smsID := insertPendingSms(t, tx, userID, nil, &deviceID, nil)
	report := func(status string) {
		t.Helper()
		if _, err := q.UpdateSmsDeviceTook(context.Background(), sqlcdb.UpdateSmsDeviceTookParams{
			DeviceTookID: uuid.NullUUID{UUID: deviceID, Valid: true}, Status: status, ID: smsID,
		}); err != nil {
			t.Fatalf("report %s: %v", status, err)
		}
	}

	report("processing")
	// NOW() внутри транзакции не меняется, поэтому перезапись видна только на заведомо старом значении.
	earlier := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := tx.Exec(`UPDATE sms SET processing_at = $1 WHERE id = $2`, earlier, smsID); err != nil {
		t.Fatalf("backdate processing_at: %v", err)
	}
	report("sent")

	processingAt, sentAt := readEntryTimes(t, tx, smsID)
	if processingAt == nil || !processingAt.Equal(earlier) {
		t.Fatalf("processing_at must keep the first report time %v, got %v", earlier, processingAt)
	}
	if sentAt == nil {
		t.Fatal("sent report must set sent_at")
	}
}

func TestStatusAtPreservesDeviceTimeAndIgnoresDatabaseUpdates(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userID)
	smsID := insertPendingSms(t, tx, userID, nil, &deviceID, nil)
	event := time.Date(2026, 1, 1, 0, 0, 0, 123000000, time.UTC)
	params := sqlcdb.UpdateSmsDeviceTookParams{DeviceTookID: uuid.NullUUID{UUID: deviceID, Valid: true}, Status: "sent", ID: smsID, StatusAt: sql.NullTime{Time: event, Valid: true}}
	row, err := q.UpdateSmsDeviceTook(context.Background(), params)
	if err != nil {
		t.Fatal(err)
	}
	if !row.StatusAt.Valid || !row.StatusAt.Time.Equal(event) || row.UpdatedAt.Equal(event) {
		t.Fatalf("wrong timestamps: %+v", row)
	}
	// A repeat report cannot rewrite an existing event time.
	params.StatusAt.Time = event.Add(time.Hour)
	row, err = q.UpdateSmsDeviceTook(context.Background(), params)
	if err != nil {
		t.Fatal(err)
	}
	if !row.StatusAt.Time.Equal(event) {
		t.Fatalf("duplicate changed event time: %v", row.StatusAt)
	}
	if _, err := tx.Exec(`UPDATE sms SET updated_at = NOW() WHERE id = $1`, smsID); err != nil {
		t.Fatal(err)
	}
	found, err := q.FindSmsByID(context.Background(), sqlcdb.FindSmsByIDParams{ID: smsID, UserID: userID})
	if err != nil {
		t.Fatal(err)
	}
	if !found.StatusAt.Time.Equal(event) {
		t.Fatal("database update changed event time")
	}
	// A new status from a legacy client must not inherit the previous event's time.
	params.Status = "delivered"
	params.StatusAt = sql.NullTime{}
	row, err = q.UpdateSmsDeviceTook(context.Background(), params)
	if err != nil {
		t.Fatal(err)
	}
	if !row.StatusAt.Valid {
		t.Fatal("legacy report must have server event time")
	}
}

func TestIncomingStatusAtBatchKeepsUnknownTimes(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userID)
	event := "2026-01-01T00:00:00.123Z"
	rows, err := q.CreateIncomingSmsBatch(context.Background(), sqlcdb.CreateIncomingSmsBatchParams{
		UserID: userID, DeviceTookID: deviceID, Messages: []string{"known", "legacy"}, PhoneNumbers: []string{"+71110000000", "+71110000000"}, SimTookIds: []string{"", ""}, StatusAts: []string{event, ""},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("got %d rows", len(rows))
	}
	for _, row := range rows {
		if row.Message == "known" {
			if !row.StatusAt.Valid || row.StatusAt.Time.UTC().Format(time.RFC3339Nano) != event {
				t.Fatalf("lost event time: %v", row.StatusAt)
			}
		} else if !row.StatusAt.Valid {
			t.Fatal("legacy incoming must have server event time")
		}
	}
}
