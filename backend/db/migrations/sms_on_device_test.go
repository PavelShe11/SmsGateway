package migrations_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestSmsOnDeviceMigrationRoundTrip(t *testing.T) {
	db := openTestDB(t)
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	// All DDL and fixtures are isolated and rolled back, including on a failed assertion.
	schema := "rename_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := tx.Exec(`CREATE SCHEMA ` + schema + `; SET LOCAL search_path TO ` + schema + `, public`); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob("*.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	apply := func(file string) {
		t.Helper()
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(string(b)); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
	}
	for _, file := range files {
		// pg_cron is cluster infrastructure bound to its configured database,
		// not part of the SMS schema under test.
		if strings.HasPrefix(file, "000002_") {
			continue
		}
		if file >= "000051" {
			break
		}
		apply(file)
	}
	userID := insertUserTx(t, tx)
	deviceID := insertDeviceTx(t, tx, userID)
	var smsID string
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := tx.QueryRow(`INSERT INTO sms (user_id,message,correspondent_phone_number,direction,status,processing_at,handed_at,assigned_device_id)
        VALUES ($1,'m','+7000','outgoing','processing',$2,$2,$3) RETURNING id`, userID, at, deviceID).Scan(&smsID); err != nil {
		t.Fatal(err)
	}
	// Observe the real notification trigger via its emit function, without relying on
	// timing of asynchronous LISTEN/NOTIFY. Service-only webhook enqueue is absent here.
	if _, err := tx.Exec(`CREATE TABLE observed_events (kind text);
        CREATE OR REPLACE FUNCTION emit_user_event(kind text, uid uuid, data text DEFAULT NULL) RETURNS void LANGUAGE plpgsql AS $$
        BEGIN INSERT INTO observed_events VALUES (kind); END; $$;`); err != nil {
		t.Fatal(err)
	}
	check := func(status, column string) {
		t.Helper()
		var gotStatus, gotDevice string
		var gotAt, handedAt time.Time
		if err := tx.QueryRow(fmt.Sprintf(`SELECT status,%s,handed_at,assigned_device_id FROM sms WHERE id=$1`, column), smsID).Scan(&gotStatus, &gotAt, &handedAt, &gotDevice); err != nil {
			t.Fatal(err)
		}
		if gotStatus != status || !gotAt.Equal(at) || !handedAt.Equal(at) || gotDevice != deviceID {
			t.Fatalf("lost data: %s %v %v %s", gotStatus, gotAt, handedAt, gotDevice)
		}
		var events int
		if err := tx.QueryRow(`SELECT count(*) FROM observed_events`).Scan(&events); err != nil {
			t.Fatal(err)
		}
		if events != 0 {
			t.Fatalf("technical rename published %d events", events)
		}
	}
	apply("000051_sms_on_device.up.sql")
	check("on_device", "on_device_at")
	var predicate string
	if err := tx.QueryRow(`SELECT indexdef FROM pg_indexes WHERE schemaname=$1 AND indexname='idx_sms_out_user_on_device'`, schema).Scan(&predicate); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(predicate, "on_device_at") {
		t.Fatalf("index not renamed: %s", predicate)
	}
	apply("000051_sms_on_device.down.sql")
	check("processing", "processing_at")
	// The event trigger is restored after both directions of the rename.
	if _, err := tx.Exec(`UPDATE sms SET message='changed' WHERE id=$1`, smsID); err != nil {
		t.Fatal(err)
	}
	var events int
	if err := tx.QueryRow(`SELECT count(*) FROM observed_events`).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if events != 1 {
		t.Fatalf("event trigger not restored: %d", events)
	}
}
