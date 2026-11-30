package repo

import (
	"context"
	"database/sql"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/google/uuid"
	"os"
	"strings"
	"testing"
	"time"
)

func TestDispatchReadyCandidates(t *testing.T) {
	q, tx := newTestTx(t)
	u := insertUser(t, tx)
	d := insertDevice(t, tx, &u)
	setOnline(t, tx, d, true)
	if _, err := tx.Exec(`UPDATE devices SET status='syncing' WHERE id=$1`, d); err != nil {
		t.Fatal(err)
	}
	rows, err := q.FindBalancerCandidates(context.Background(), uuid.NullUUID{UUID: u, Valid: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Fatal("syncing device is candidate")
	}
}

func TestDispatchReadyClaim(t *testing.T) {
	q, tx := newTestTx(t)
	u := insertUser(t, tx)
	d := insertDevice(t, tx, &u)
	sms := insertPendingSms(t, tx, u, &d, nil, nil)
	p := claimParams(t, q, d, sms)
	ctx := context.Background()
	p.ConnID.UUID = uuid.New()
	if n, err := q.ClaimSmsForDevice(ctx, p); err != nil || n != 0 {
		t.Fatalf("stale %d %v", n, err)
	}
	raw, err := q.FindDeviceByIDRaw(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	p.ConnID = raw.OnlineConnID
	if _, err := tx.Exec(`UPDATE devices SET status='syncing' WHERE id=$1`, d); err != nil {
		t.Fatal(err)
	}
	if n, err := q.ClaimSmsForDevice(ctx, p); err != nil || n != 0 {
		t.Fatalf("syncing %d %v", n, err)
	}
	if _, err := tx.Exec(`UPDATE devices SET status='ready' WHERE id=$1`, d); err != nil {
		t.Fatal(err)
	}
	p.UserID = uuid.New()
	if n, err := q.ClaimSmsForDevice(ctx, p); err != nil || n != 0 {
		t.Fatalf("owner %d %v", n, err)
	}
	p.UserID = u
	if _, err := tx.Exec(`UPDATE instances SET last_seen_at=NOW()-INTERVAL '1 minute' WHERE id='test-fixture'`); err != nil {
		t.Fatal(err)
	}
	if n, err := q.ClaimSmsForDevice(ctx, p); err != nil || n != 0 {
		t.Fatalf("dead instance %d %v", n, err)
	}
	if err := q.Heartbeat(ctx, "test-fixture"); err != nil {
		t.Fatal(err)
	}
	if n, err := q.ClaimSmsForDevice(ctx, p); err != nil || n != 1 {
		t.Fatalf("ready addressed %d %v", n, err)
	}
}
func TestDispatchReadyClaimSerializesConnect(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	u, d, c := uuid.New(), uuid.New(), uuid.New()
	instance := "claim-" + uuid.NewString()
	if _, err := db.ExecContext(ctx, `INSERT INTO users(id,email) VALUES($1,$2)`, u, u.String()+"@claim.test"); err != nil {
		t.Fatal(err)
	}
	defer db.Exec(`DELETE FROM users WHERE id=$1`, u)
	if _, err := db.ExecContext(ctx, `INSERT INTO instances(id) VALUES($1)`, instance); err != nil {
		t.Fatal(err)
	}
	defer db.Exec(`DELETE FROM instances WHERE id=$1`, instance)
	if _, err := db.ExecContext(ctx, `INSERT INTO devices(id,user_id,short_id,is_online,online_conn_id,online_instance_id,status) VALUES($1,$2,$3,true,$4,$5,'ready')`, d, u, d.String()[:8], c, instance); err != nil {
		t.Fatal(err)
	}
	defer db.Exec(`DELETE FROM devices WHERE id=$1`, d)
	if _, err := db.ExecContext(ctx, `INSERT INTO device_settings(device_id,user_id,name) VALUES($1,$2,'claim')`, d, u); err != nil {
		t.Fatal(err)
	}
	locked, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		done <- postgres.NewTxManager(db).Do(ctx, func(ctx context.Context) error {
			_, err := sqlcdb.New(postgres.NewTxDB(db)).LockReadyDevice(ctx, sqlcdb.LockReadyDeviceParams{DeviceID: d, UserID: uuid.NullUUID{UUID: u, Valid: true}, ConnID: uuid.NullUUID{UUID: c, Valid: true}})
			if err != nil {
				return err
			}
			close(locked)
			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
	}()
	select {
	case <-locked:
	case e := <-done:
		t.Fatal(e)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		close(release)
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `SET LOCAL lock_timeout='100ms'`); err != nil {
		t.Fatal(err)
	}
	_, blockedErr := tx.ExecContext(ctx, `UPDATE devices SET online_conn_id=$2 WHERE id=$1`, d, uuid.New())
	tx.Rollback()
	close(release)
	if blockedErr == nil || !strings.Contains(blockedErr.Error(), "55P03") {
		t.Fatalf("Connect did not block on assignment lock: %v", blockedErr)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE devices SET online_conn_id=$2 WHERE id=$1`, d, uuid.New()); err != nil {
		t.Fatal(err)
	}
	var status string
	if err := db.QueryRowContext(ctx, `SELECT status FROM devices WHERE id=$1`, d).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "syncing" {
		t.Fatal(status)
	}
}
