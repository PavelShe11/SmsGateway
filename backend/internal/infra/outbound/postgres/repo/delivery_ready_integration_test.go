package repo

import (
	"context"
	"database/sql"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/google/uuid"
	"os"
	"sync"
	"testing"
	"time"
)

func TestDeliveryReadyUnifiedFIFOAndRecovery(t *testing.T) {
	q, tx := newTestTx(t)
	u := insertUser(t, tx)
	d := insertDevice(t, tx, &u)
	setOnline(t, tx, d, true)
	var conn uuid.NullUUID
	if err := tx.QueryRow(`SELECT online_conn_id FROM devices WHERE id=$1`, d).Scan(&conn); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour).Truncate(time.Microsecond)
	first := assignSmsAt(t, tx, u, d, "pending", old)
	setHanded(t, tx, first)
	second := assignSmsAt(t, tx, u, d, "pending", old.Add(time.Second))
	assignSms(t, tx, u, d, "on_device")
	assignSms(t, tx, u, d, "sent")
	params := sqlcdb.FindSmsDeliveryForDeviceParams{DeviceID: d, UserID: uuid.NullUUID{UUID: u, Valid: true}, ConnID: conn}
	rows, err := q.FindSmsDeliveryForDevice(context.Background(), params)
	if err != nil || len(rows) != 2 || rows[0].ID != first || rows[1].ID != second {
		t.Fatalf("unified FIFO %v %v", rows, err)
	}
	if _, err := tx.Exec(`INSERT INTO dispatch_tasks(user_id,traceparent) VALUES($1,'original')`, u); err != nil {
		t.Fatal(err)
	}
	if err := q.EnqueueUndeliveredDispatchTasks(context.Background()); err != nil {
		t.Fatal(err)
	}
	var trace string
	if err := tx.QueryRow(`SELECT traceparent FROM dispatch_tasks WHERE user_id=$1 AND status='queued'`, u).Scan(&trace); err != nil || trace != "original" {
		t.Fatalf("trace %s %v", trace, err)
	}
	var handed time.Time
	if err := tx.QueryRow(`SELECT handed_at FROM sms WHERE id=$1`, first).Scan(&handed); err != nil {
		t.Fatal(err)
	}
	for _, id := range []uuid.UUID{first, second} {
		n, err := q.ReserveSmsDelivery(context.Background(), sqlcdb.ReserveSmsDeliveryParams{SmsID: id, DeviceID: d, UserID: params.UserID, ConnID: conn})
		if err != nil || n != 1 {
			t.Fatalf("reserve %d %v", n, err)
		}
	}
	rows, err = q.FindSmsDeliveryForDevice(context.Background(), params)
	if err != nil || len(rows) != 0 {
		t.Fatalf("reserved still visible %v %v", rows, err)
	}
	if _, err := tx.Exec(`DELETE FROM dispatch_tasks WHERE user_id=$1`, u); err != nil {
		t.Fatal(err)
	}
	if err := q.EnqueueUndeliveredDispatchTasks(context.Background()); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM dispatch_tasks WHERE user_id=$1`, u).Scan(&count); err != nil || count != 0 {
		t.Fatal("reserved work must not enqueue again", err)
	}
	newer := uuid.New()
	if _, err := tx.Exec(`UPDATE devices SET online_conn_id=$2 WHERE id=$1;`, d, newer); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`UPDATE devices SET status='ready' WHERE id=$1`, d); err != nil {
		t.Fatal(err)
	}
	n, err := q.ReserveSmsDelivery(context.Background(), sqlcdb.ReserveSmsDeliveryParams{SmsID: first, DeviceID: d, UserID: params.UserID, ConnID: uuid.NullUUID{UUID: newer, Valid: true}})
	if err != nil || n != 1 {
		t.Fatal(n, err)
	}
	var after time.Time
	if err := tx.QueryRow(`SELECT handed_at FROM sms WHERE id=$1`, first).Scan(&after); err != nil || !after.Equal(handed) {
		t.Fatal("handed_at changed", err)
	}
}

func TestDeliveryReadyConcurrentReservation(t *testing.T) {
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
	u, d, c, id := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	instance := "delivery-" + uuid.NewString()
	if _, err := db.ExecContext(ctx, `INSERT INTO users(id,email) VALUES($1,$2)`, u, u.String()+"@delivery.test"); err != nil {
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
	if _, err := db.ExecContext(ctx, `INSERT INTO sms(id,user_id,message,correspondent_phone_number,direction,status,assigned_device_id) VALUES($1,$2,'m','+7','outgoing','pending',$3)`, id, u, d); err != nil {
		t.Fatal(err)
	}
	repo := NewSmsRepo(postgres.NewTxDB(db))
	txm := postgres.NewTxManager(db)
	start := make(chan struct{})
	results := make(chan bool, 2)
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			var won bool
			err := txm.Do(ctx, func(ctx context.Context) error {
				var err error
				won, err = repo.ReserveDelivery(ctx, id, d, u, c)
				return err
			})
			results <- won
			errs <- err
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	close(errs)
	wins := 0
	for won := range results {
		if won {
			wins++
		}
	}
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if wins != 1 {
		t.Fatal("expected one winner", wins)
	}
	if _, err := db.Exec(`UPDATE sms SET status='on_device' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	err = txm.Do(ctx, func(ctx context.Context) error {
		won, e := repo.ReserveDelivery(ctx, id, d, u, c)
		if won {
			t.Error("confirmed status reserved")
		}
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
}
