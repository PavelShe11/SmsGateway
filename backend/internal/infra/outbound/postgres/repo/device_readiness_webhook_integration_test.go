package repo

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres"
	"github.com/PavelShe11/SmsGateway/backend/internal/service"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"
)

type readinessHooks struct {
	service.WebhookEnqueuer
	err error
}

func (h *readinessHooks) EnqueueDeviceInfoIfChanged(ctx context.Context, u uuid.UUID, b, a *entity.Device) error {
	if err := h.WebhookEnqueuer.EnqueueDeviceInfoIfChanged(ctx, u, b, a); err != nil {
		return err
	}
	return h.err
}
func TestDeviceReadinessWebhookAtomicIntegration(t *testing.T) {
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
	user, id, conn := uuid.New(), uuid.New(), uuid.New()
	if _, err = db.Exec(`INSERT INTO users(id,email) VALUES($1,$2);`, user, user.String()+"@readiness-hook.test"); err != nil {
		t.Fatal(err)
	}
	defer db.Exec(`DELETE FROM users WHERE id=$1`, user)
	if _, err = db.Exec(`INSERT INTO devices(id,user_id,short_id,is_online,online_conn_id,online_instance_id) VALUES($1,$2,$3,true,$4,'hook-instance')`, id, user, id.String()[:8], conn); err != nil {
		t.Fatal(err)
	}
	defer db.Exec(`DELETE FROM devices WHERE id=$1`, id)
	if _, err = db.Exec(`INSERT INTO webhooks(user_id,url,events) VALUES($1,'https://example.test/hook',ARRAY['device:info_updated'])`, user); err != nil {
		t.Fatal(err)
	}
	listener, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close(ctx)
	if _, err = listener.Exec(ctx, `LISTEN user_event`); err != nil {
		t.Fatal(err)
	}
	events := func() int {
		n := 0
		for {
			c, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
			ev, e := listener.WaitForNotification(c)
			cancel()
			if e != nil {
				return n
			}
			var v struct {
				Kind string `json:"kind"`
				User string `json:"user_id"`
			}
			if json.Unmarshal([]byte(ev.Payload), &v) == nil && v.User == user.String() && v.Kind == "device" {
				n++
			}
		}
	}
	txdb := postgres.NewTxDB(db)
	hooks := &readinessHooks{WebhookEnqueuer: postgres.NewWebhookEnqueuer(txdb), err: errors.New("hook failure")}
	tasks := &readyIntegrationTasks{repo: NewDispatchTaskRepo(txdb)}
	svc := service.NewDeviceService(service.DeviceDeps{Tx: postgres.NewTxManager(db), DeviceRepo: NewDeviceRepo(txdb), Webhooks: hooks, Tasks: tasks, InstanceID: "hook-instance", Log: zap.NewNop()})
	check := func(status string, wantTasks, wantHooks int) {
		t.Helper()
		var got string
		var nt, nh int
		if err := db.QueryRow(`SELECT status FROM devices WHERE id=$1`, id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(`SELECT count(*) FROM dispatch_tasks WHERE user_id=$1`, user).Scan(&nt); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(`SELECT count(*) FROM webhook_deliveries wd JOIN webhooks w ON w.id=wd.webhook_id WHERE w.user_id=$1`, user).Scan(&nh); err != nil {
			t.Fatal(err)
		}
		if got != status || nt != wantTasks || nh != wantHooks {
			t.Fatalf("state %s tasks%d hooks%d", got, nt, nh)
		}
	}
	if err := svc.Ready(ctx, id, user, conn); !errors.Is(err, hooks.err) {
		t.Fatalf("err %v", err)
	}
	check("syncing", 0, 0)
	if n := events(); n != 0 {
		t.Fatalf("rollback emitted %d events", n)
	}
	hooks.err = nil
	if err := svc.Ready(ctx, id, user, conn); err != nil {
		t.Fatal(err)
	}
	check("ready", 1, 1)
	if n := events(); n != 1 {
		t.Fatalf("ready emitted %d events", n)
	}
	var payload string
	if err := db.QueryRow(`SELECT payload->>'status' FROM webhook_deliveries wd JOIN webhooks w ON w.id=wd.webhook_id WHERE w.user_id=$1`, user).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	if payload != "ready" {
		t.Fatalf("payload %s", payload)
	}
	if err := svc.Ready(ctx, id, user, conn); err != nil {
		t.Fatal(err)
	}
	check("ready", 1, 1)
	if n := events(); n != 0 {
		t.Fatalf("duplicate emitted %d events", n)
	}
	if _, err := svc.Disconnect(ctx, id, conn); err != nil {
		t.Fatal(err)
	}
	check("syncing", 1, 1)
	if err := db.QueryRow(`SELECT payload->>'status' FROM webhook_deliveries wd JOIN webhooks w ON w.id=wd.webhook_id WHERE w.user_id=$1`, user).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	if payload != "syncing" {
		t.Fatalf("disconnect snapshot %s", payload)
	}
}
