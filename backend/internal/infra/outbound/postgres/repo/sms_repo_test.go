package repo

import (
	"database/sql"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/google/uuid"
)

// Запросы записи статуса возвращают строку формы FindSmsByID и идут через общий маппинг:
// имя устройства и слот SIM приходят из джойнов и теряться не должны.
func TestSmsFromRow_KeepsJoinedDeviceNameAndSimSlot(t *testing.T) {
	deviceID := uuid.New()
	row := sqlcdb.FindSmsByIDRow{
		ID:             uuid.New(),
		Status:         "sent",
		DeviceTookID:   uuid.NullUUID{UUID: deviceID, Valid: true},
		DeviceTookName: sql.NullString{String: "Pixel", Valid: true},
		SimTookSlot:    sql.NullInt32{Int32: 1, Valid: true},
	}

	sms := smsFromRow(row)

	if sms.ID != row.ID || string(sms.Status) != "sent" {
		t.Fatalf("id and status must be mapped, got %s %q", sms.ID, sms.Status)
	}
	if sms.DeviceTookID == nil || *sms.DeviceTookID != deviceID {
		t.Fatalf("device_took_id must be mapped, got %v", sms.DeviceTookID)
	}
	if sms.DeviceTookName == nil || *sms.DeviceTookName != "Pixel" {
		t.Fatalf("device name from the join must be mapped, got %v", sms.DeviceTookName)
	}
	if sms.SimTookSlot == nil || *sms.SimTookSlot != 1 {
		t.Fatalf("sim slot from the join must be mapped, got %v", sms.SimTookSlot)
	}
	if sms.Error != nil || sms.SimTookID != nil {
		t.Fatal("NULL columns must stay nil")
	}

	// Результат обеих записей приводится к той же форме: разойдутся поля — не соберётся.
	_ = smsFromRow(sqlcdb.FindSmsByIDRow(sqlcdb.UpdateSmsStatusRow{}))
	_ = smsFromRow(sqlcdb.FindSmsByIDRow(sqlcdb.UpdateSmsDeviceTookRow{}))
}
