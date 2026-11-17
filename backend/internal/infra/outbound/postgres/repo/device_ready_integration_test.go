package repo

import (
	"context"
	"database/sql"
	"errors"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres"
	"github.com/PavelShe11/SmsGateway/backend/internal/service"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"os"
	"testing"
)

type readyIntegrationTasks struct {
	repo  *DispatchTaskRepo
	err   error
	wakes int
}

func (e *readyIntegrationTasks) Enqueue(ctx context.Context, id uuid.UUID) error {
	if err := e.repo.Enqueue(ctx, id); err != nil {
		return err
	}
	return e.err
}
func (e *readyIntegrationTasks) Wake() { e.wakes++ }
func TestDeviceReadyAtomicIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	user, device, conn := uuid.New(), uuid.New(), uuid.New()
	if _, err := db.Exec(`INSERT INTO users(id,email) VALUES($1,$2)`, user, user.String()+"@ready.test"); err != nil {
		t.Fatal(err)
	}
	defer db.Exec(`DELETE FROM users WHERE id=$1`, user)
	if _, err := db.Exec(`INSERT INTO devices(id,user_id,short_id,is_online,online_conn_id,online_instance_id) VALUES($1,$2,$3,true,$4,'ready-test')`, device, user, device.String()[:8], conn); err != nil {
		t.Fatal(err)
	}
	defer db.Exec(`DELETE FROM devices WHERE id=$1`, device)
	txdb := postgres.NewTxDB(db)
	tasks := &readyIntegrationTasks{repo: NewDispatchTaskRepo(txdb), err: errors.New("injected enqueue failure")}
	svc := service.NewDeviceService(service.DeviceDeps{Tx: postgres.NewTxManager(db), DeviceRepo: NewDeviceRepo(txdb), Tasks: tasks, InstanceID: "ready-test", Log: zap.NewNop()})
	check := func(status string, n int) {
		t.Helper()
		var got string
		var count int
		if err := db.QueryRow(`SELECT status FROM devices WHERE id=$1`, device).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(`SELECT count(*) FROM dispatch_tasks WHERE user_id=$1`, user).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if got != status || count != n {
			t.Fatalf("got %s/%d want %s/%d", got, count, status, n)
		}
	}
	if err := svc.Ready(ctx, device, user, conn); !errors.Is(err, tasks.err) {
		t.Fatalf("err %v", err)
	}
	check("syncing", 0)
	if tasks.wakes != 0 {
		t.Fatal("wake before rollback")
	}
	tasks.err = nil
	if err := svc.Ready(ctx, device, user, uuid.New()); err != nil {
		t.Fatal(err)
	}
	check("syncing", 0)
	if err := svc.Ready(ctx, device, uuid.New(), conn); err != nil {
		t.Fatal(err)
	}
	check("syncing", 0)
	if err := svc.Ready(ctx, device, user, conn); err != nil {
		t.Fatal(err)
	}
	check("ready", 1)
	if err := svc.Ready(ctx, device, user, conn); err != nil {
		t.Fatal(err)
	}
	check("ready", 1)
	if tasks.wakes != 1 {
		t.Fatalf("wakes %d", tasks.wakes)
	}
}
