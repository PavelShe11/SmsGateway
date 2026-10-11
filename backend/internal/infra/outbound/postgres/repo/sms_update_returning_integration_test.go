package repo

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/google/uuid"
)

// Запись статуса возвращает строку уже с новым значением; чужому пользователю — ничего.
func TestUpdateSmsStatus_ReturnsUpdatedRow(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	smsID := insertPendingSms(t, tx, userID, nil, nil, nil)

	row, err := q.UpdateSmsStatus(context.Background(), sqlcdb.UpdateSmsStatusParams{
		Status: "canceled", ID: smsID, UserID: userID,
	})
	if err != nil {
		t.Fatalf("update status: %v", err)
	}
	if row.ID != smsID || row.Status != "canceled" {
		t.Fatalf("write must return the updated row, got id=%s status=%q", row.ID, row.Status)
	}

	_, err = q.UpdateSmsStatus(context.Background(), sqlcdb.UpdateSmsStatusParams{
		Status: "pending", ID: smsID, UserID: uuid.New(),
	})
	if !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("foreign user must get no row, got %v", err)
	}
	if status, _, _ := readSms(t, tx, smsID); status != "canceled" {
		t.Fatalf("foreign user must not change the sms, status=%q", status)
	}
}

// Отчёт устройства возвращает строку с новым статусом и проставленным device_took_id.
func TestUpdateSmsDeviceTook_ReturnsUpdatedRow(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deviceID := insertDevice(t, tx, &userID)
	smsID := insertPendingSms(t, tx, userID, nil, &deviceID, nil)

	row, err := q.UpdateSmsDeviceTook(context.Background(), sqlcdb.UpdateSmsDeviceTookParams{
		DeviceTookID: uuid.NullUUID{UUID: deviceID, Valid: true},
		Status:       "processing",
		ID:           smsID,
	})
	if err != nil {
		t.Fatalf("update device took: %v", err)
	}
	if row.ID != smsID || row.Status != "processing" {
		t.Fatalf("write must return the updated row, got id=%s status=%q", row.ID, row.Status)
	}
	if !row.DeviceTookID.Valid || row.DeviceTookID.UUID != deviceID {
		t.Fatalf("returned row must carry device_took_id, got %v", row.DeviceTookID)
	}
}
