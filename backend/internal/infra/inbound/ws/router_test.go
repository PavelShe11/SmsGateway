package ws

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common/controller"
	"github.com/gorilla/websocket"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type fakeHeartbeatDeviceService struct {
	ready       func(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error
	calledWith  uuid.UUID
	staleOwners []uuid.UUID // Task 5: настраивается тестом, по умолчанию nil
}

func (f *fakeHeartbeatDeviceService) UpdateHeartbeat(ctx context.Context, deviceID uuid.UUID, battery int32, isCharging bool, simList []entity.SimInfo, agentVersion, androidVersion *string) ([]uuid.UUID, error) {
	f.calledWith = deviceID
	return f.staleOwners, nil
}

// fakeSmsDispatcherForHeartbeat — свой мини-фейк в пакете ws: пакет ws не видит
// fakeSmsDispatcher из пакета handler.
type fakeSmsDispatcherForHeartbeat struct {
	dispatchedFor []uuid.UUID
}

func (f *fakeSmsDispatcherForHeartbeat) DispatchForUser(ctx context.Context, userID uuid.UUID) {
	f.dispatchedFor = append(f.dispatchedFor, userID)
}

func TestWsRouter_HandleHeartbeat_CallsDeviceService(t *testing.T) {
	svc := &fakeHeartbeatDeviceService{}
	r := &Router{deviceSvc: svc, log: zap.NewNop()}

	deviceID := uuid.New()
	data, _ := json.Marshal(map[string]any{"battery": 80, "is_charging": true})

	r.handleHeartbeat(context.Background(), deviceID, uuid.New(), data)

	if svc.calledWith != deviceID {
		t.Fatalf("expected UpdateHeartbeat called for %s", deviceID)
	}
}

// Триггер 6b (docs/sms-dispatch-design.md §5): каждый бывший владелец, который
// UpdateHeartbeat вернул в staleOwners, должен получить DispatchForUser.
func TestWsRouter_HandleHeartbeat_DispatchesForStaleOwners(t *testing.T) {
	staleOwner := uuid.New()
	svc := &fakeHeartbeatDeviceService{staleOwners: []uuid.UUID{staleOwner}}
	dispatcher := &fakeSmsDispatcherForHeartbeat{}
	r := &Router{deviceSvc: svc, smsSvc: dispatcher, log: zap.NewNop()}

	data, _ := json.Marshal(map[string]any{"battery": 80, "is_charging": true})
	r.handleHeartbeat(context.Background(), uuid.New(), uuid.New(), data)

	if len(dispatcher.dispatchedFor) != 1 || dispatcher.dispatchedFor[0] != staleOwner {
		t.Fatalf("expected DispatchForUser called for %s, got %v", staleOwner, dispatcher.dispatchedFor)
	}
}

func (f *fakeHeartbeatDeviceService) Ready(ctx context.Context, d, u, c uuid.UUID) error {
	if f.ready != nil {
		return f.ready(ctx, d, u, c)
	}
	return nil
}

func readySocket(t *testing.T) *websocket.Conn {
	t.Helper()
	ch := make(chan *websocket.Conn, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, e := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if e != nil {
			t.Error(e)
			return
		}
		ch <- c
	}))
	t.Cleanup(srv.Close)
	c, _, e := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { c.Close() })
	return <-ch
}
func TestRouterReadyFencesErrorClose(t *testing.T) {
	ctrl := controller.NewWs(zap.NewNop())
	device, user, a, b := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	ctrl.Register(device, readySocket(t), user, a)
	calls := 0
	svc := &fakeHeartbeatDeviceService{ready: func(_ context.Context, d, u, c uuid.UUID) error {
		calls++
		if d != device || u != user || c != a {
			t.Fatal("wrong identity")
		}
		ctrl.Register(device, readySocket(t), user, b)
		return errors.New("database")
	}}
	r := NewRouter(ctrl, svc, nil, zap.NewNop())
	r.handleReady(context.Background(), device, uuid.New(), json.RawMessage(`{}`))
	if calls != 0 {
		t.Fatal("stale ready called service")
	}
	r.handleReady(context.Background(), device, a, json.RawMessage(`{}`))
	if calls != 1 {
		t.Fatal("ready missing")
	}
	if _, ok := ctrl.GetConnection(device, b); !ok {
		t.Fatal("old error closed new connection")
	}
	ctrl.CloseConnection(device, b)
}
func TestRouterReadyFailureClosesConnection(t *testing.T) {
	ctrl := controller.NewWs(zap.NewNop())
	device, user, c := uuid.New(), uuid.New(), uuid.New()
	ctrl.Register(device, readySocket(t), user, c)
	svc := &fakeHeartbeatDeviceService{ready: func(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error { return errors.New("database") }}
	r := NewRouter(ctrl, svc, nil, zap.NewNop())
	r.handleReady(context.Background(), device, c, json.RawMessage(`{}`))
	if _, ok := ctrl.GetConnection(device, c); ok {
		t.Fatal("failed ready kept socket")
	}
}
