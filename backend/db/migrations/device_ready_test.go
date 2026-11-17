package migrations_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestDeviceReadyMigration(t *testing.T) {
	db := openTestDB(t)
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	schema := "ready_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := tx.Exec(`CREATE SCHEMA ` + schema + `; SET LOCAL search_path TO ` + schema + `, public`); err != nil {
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
	files, err := filepath.Glob("*.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if file >= "000052" {
			break
		}
		if strings.HasPrefix(file, "000002_") {
			continue
		} // pg_cron is cluster infrastructure.
		apply(file)
	}
	userID := insertUserTx(t, tx)
	deviceID := insertDeviceTx(t, tx, userID)
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	var smsID string
	if err := tx.QueryRow(`INSERT INTO sms(user_id,message,correspondent_phone_number,direction,status,assigned_device_id,handed_at)
 VALUES($1,'m','+7000','outgoing','pending',$2,$3) RETURNING id`, userID, deviceID, at).Scan(&smsID); err != nil {
		t.Fatal(err)
	}
	apply("000052_device_ready_delivery.up.sql")
	checkStatus := func(want string) {
		t.Helper()
		var got string
		if err := tx.QueryRow(`SELECT status FROM devices WHERE id=$1`, deviceID).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("device status=%s, want %s", got, want)
		}
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	checkStatus("syncing")
	var insertedStatus string
	if err := tx.QueryRow(`INSERT INTO devices(short_id) VALUES('NEWREADY') RETURNING status`).Scan(&insertedStatus); err != nil {
		t.Fatal(err)
	}
	if insertedStatus != "syncing" {
		t.Fatalf("new device status=%s", insertedStatus)
	}
	exec(`UPDATE devices SET battery=42,last_online_at=NOW() WHERE id=$1`, deviceID)
	checkStatus("syncing")
	connA, connB := uuid.New(), uuid.New()
	exec(`UPDATE devices SET is_online=true,online_conn_id=$2 WHERE id=$1`, deviceID, connA)
	exec(`UPDATE devices SET status='ready' WHERE id=$1`, deviceID)
	checkStatus("ready")
	exec(`UPDATE devices SET online_conn_id=$2 WHERE id=$1`, deviceID, connB)
	checkStatus("syncing")
	exec(`UPDATE devices SET status='ready' WHERE id=$1`, deviceID)
	exec(`UPDATE devices SET user_id=NULL WHERE id=$1`, deviceID)
	checkStatus("syncing")
	exec(`UPDATE devices SET user_id=$2 WHERE id=$1`, deviceID, userID)
	checkStatus("syncing")
	exec(`UPDATE devices SET status='ready' WHERE id=$1`, deviceID)
	// Stale cleanup must leave the new ready connection alone.
	exec(`UPDATE devices SET is_online=false,online_conn_id=NULL WHERE id=$1 AND online_conn_id=$2`, deviceID, connA)
	checkStatus("ready")
	exec(`UPDATE devices SET is_online=false,online_conn_id=NULL WHERE id=$1 AND online_conn_id=$2`, deviceID, connB)
	checkStatus("syncing")
	// Invalid values are rejected, while attempts to mark offline ready are reset.
	exec(`UPDATE devices SET is_online=true,online_conn_id=$2 WHERE id=$1`, deviceID, connB)
	exec(`SAVEPOINT invalid_status`)
	if _, err := tx.Exec(`UPDATE devices SET status='unknown' WHERE id=$1`, deviceID); err == nil {
		t.Fatal("unknown status accepted")
	}
	exec(`ROLLBACK TO SAVEPOINT invalid_status`)
	exec(`UPDATE devices SET is_online=false,online_conn_id=NULL WHERE id=$1`, deviceID)
	exec(`UPDATE devices SET status='ready' WHERE id=$1`, deviceID)
	checkStatus("syncing")
	exec(`SAVEPOINT invalid_insert`)
	if _, err := tx.Exec(`INSERT INTO devices(short_id,status) VALUES('BADREADY','ready')`); err == nil {
		t.Fatal("offline ready INSERT accepted")
	}
	exec(`ROLLBACK TO SAVEPOINT invalid_insert`)
	exec(`UPDATE sms SET delivery_conn_id=$2 WHERE id=$1`, smsID, connB)
	apply("000052_device_ready_delivery.down.sql")
	var handed time.Time
	if err := tx.QueryRow(`SELECT handed_at FROM sms WHERE id=$1`, smsID).Scan(&handed); err != nil {
		t.Fatal(err)
	}
	if !handed.Equal(at) {
		t.Fatalf("handed_at lost: %v", handed)
	}
	apply("000052_device_ready_delivery.up.sql")
	checkStatus("syncing")
}
