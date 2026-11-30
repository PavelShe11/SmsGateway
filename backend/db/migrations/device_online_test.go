package migrations_test

import "testing"

// «Онлайн без соединения» и «соединение без онлайна» — оба рассинхрона должен
// отбить CHECK devices_online_consistent.
func TestDevices_OnlineRequiresConnID(t *testing.T) {
	db := openTestDB(t)

	for _, set := range []string{
		`is_online = true`,
		`online_conn_id = gen_random_uuid()`,
	} {
		tx, err := db.Begin()
		if err != nil {
			t.Fatalf("begin: %v", err)
		}
		deviceID := insertDeviceTx(t, tx, insertUserTx(t, tx))
		if _, err := tx.Exec(`UPDATE devices SET `+set+` WHERE id = $1`, deviceID); err == nil {
			t.Fatalf("%q must be rejected by CHECK", set)
		}
		_ = tx.Rollback()
	}
}
