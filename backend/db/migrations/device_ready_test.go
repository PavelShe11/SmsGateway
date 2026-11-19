package migrations_test

import (
	"testing"

	"github.com/google/uuid"
)

func TestDeviceReadiness(t *testing.T) {
	db := openTestDB(t)
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	userID := insertUserTx(t, tx)
	deviceID := insertDeviceTx(t, tx, userID)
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
}
