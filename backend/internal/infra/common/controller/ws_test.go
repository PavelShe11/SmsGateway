package controller

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"go.uber.org/zap"
)

// newTestWsConn поднимает реальный WS-хендшейк через httptest.Server: Disconnect
// теперь безусловно зовёт conn.Close(), а gorilla паникует на нулевом *websocket.Conn,
// так что для веток, доходящих до Close(), нужен настоящий коннект, а не заглушка.
func newTestWsConn(t *testing.T) *websocket.Conn {
	t.Helper()
	upgrader := websocket.Upgrader{}
	connCh := make(chan *websocket.Conn, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("upgrade failed: %v", err)
			return
		}
		connCh <- c
	}))
	t.Cleanup(srv.Close)

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	client, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial failed: %v", err)
	}
	t.Cleanup(func() { client.Close() })

	return <-connCh
}

func TestWsController_Disconnect_SameConn_Removes(t *testing.T) {
	c := NewWs(zap.NewNop())
	deviceID := uuid.New()
	conn := newTestWsConn(t)

	c.Register(deviceID, conn, uuid.New(), uuid.New())

	removed := c.Disconnect(deviceID, conn)

	if !removed {
		t.Fatal("expected Disconnect to remove the matching connection")
	}
	if _, ok := c.Get(deviceID); ok {
		t.Fatal("expected no connection after removal")
	}
}

func TestWsController_Disconnect_StaleConn_DoesNotRemoveNewer(t *testing.T) {
	c := NewWs(zap.NewNop())
	deviceID := uuid.New()
	userID := uuid.New()
	oldConn, newConn := newTestWsConn(t), newTestWsConn(t)

	c.Register(deviceID, oldConn, userID, uuid.New())
	c.Register(deviceID, newConn, userID, uuid.New())

	removed := c.Disconnect(deviceID, oldConn)

	if removed {
		t.Fatal("stale connection must not report removal")
	}
	if gotUserID, ok := c.Get(deviceID); !ok || gotUserID != userID {
		t.Fatalf("expected the newer registration to survive, got ok=%v userID=%v", ok, gotUserID)
	}
}

func TestWsController_Disconnect_NilConn_ForcesRemoval(t *testing.T) {
	c := NewWs(zap.NewNop())
	deviceID := uuid.New()
	conn := newTestWsConn(t)

	c.Register(deviceID, conn, uuid.New(), uuid.New())

	removed := c.Disconnect(deviceID, nil)

	if !removed {
		t.Fatal("expected Disconnect(deviceID, nil) to force-remove whatever is registered")
	}
	if _, ok := c.Get(deviceID); ok {
		t.Fatal("expected no connection after forced removal")
	}
}

func TestWsController_Write_DeviceNotConnected_ReturnsError(t *testing.T) {
	c := NewWs(zap.NewNop())

	if err := c.Write(uuid.New(), []byte(`{}`)); err == nil {
		t.Fatal("expected error writing to a device with no registered connection")
	}
}

func TestWsController_On_RegistersHandler_UsedByDispatch(t *testing.T) {
	c := NewWs(zap.NewNop())
	var called bool
	c.On("test:event", func(ctx context.Context, deviceID, connID uuid.UUID, data json.RawMessage) {
		called = true
	})

	h, ok := c.handlers["test:event"]
	if !ok {
		t.Fatal("expected handler to be registered")
	}
	h(context.Background(), uuid.New(), uuid.New(), nil)
	if !called {
		t.Fatal("expected registered handler to be callable")
	}
}

// CloseAll отдаёт то, чем инстанс владел, вместе с идентичностью соединений: снимать
// устройства с онлайна нужно тем же connID, каким их туда поставили.
func TestCloseAll_ReturnsConnectionsAndEmptiesRegistry(t *testing.T) {
	ws := NewWs(zap.NewNop())
	deviceA, connA := uuid.New(), uuid.New()
	deviceB, connB := uuid.New(), uuid.New()
	ws.Register(deviceA, newTestWsConn(t), uuid.New(), connA)
	ws.Register(deviceB, newTestWsConn(t), uuid.New(), connB)

	got := ws.CloseAll()

	if len(got) != 2 {
		t.Fatalf("got %d connections, want 2", len(got))
	}
	byDevice := map[uuid.UUID]uuid.UUID{}
	for _, c := range got {
		byDevice[c.DeviceID] = c.ConnID
	}
	if byDevice[deviceA] != connA || byDevice[deviceB] != connB {
		t.Fatalf("conn ids do not match registration: %+v", byDevice)
	}
	if len(ws.CloseAll()) != 0 {
		t.Fatal("registry must be empty after CloseAll")
	}
}

// После остановки инстанс не должен делать вид, что всё ещё владеет сокетами:
// иначе deliver сочтёт устройство локальным и не опубликует сигнал.
func TestWrite_AfterCloseAllReportsNotConnected(t *testing.T) {
	ws := NewWs(zap.NewNop())
	deviceID := uuid.New()
	ws.Register(deviceID, newTestWsConn(t), uuid.New(), uuid.New())
	ws.CloseAll()

	if err := ws.Write(deviceID, []byte("{}")); err == nil {
		t.Fatal("write to a closed registry must fail")
	}
}

func TestReadyConnectionFencing(t *testing.T) {
	c := NewWs(zap.NewNop())
	device, user, oldID, newID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	c.Register(device, newTestWsConn(t), user, oldID)
	c.Register(device, newTestWsConn(t), user, newID)
	if _, ok := c.GetConnection(device, oldID); ok {
		t.Fatal("old generation resolved")
	}
	if c.CloseConnection(device, oldID) {
		t.Fatal("old generation closed new socket")
	}
	if got, ok := c.GetConnection(device, newID); !ok || got != user {
		t.Fatal("new generation lost")
	}
	c.CloseConnection(device, newID)
}

func TestWriteTaskNeverRedirectsOldGeneration(t *testing.T) {
	c := NewWs(zap.NewNop())
	device, user, oldID, newID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	c.Register(device, newTestWsConn(t), user, oldID)
	old, _ := c.entry(device)
	old.writeMu.Lock()
	done := make(chan error, 1)
	go func() { done <- c.WriteTask(device, oldID, []byte(`{"event":"task:send_sms"}`)) }()
	c.Register(device, newTestWsConn(t), user, newID)
	old.writeMu.Unlock()
	if err := <-done; err == nil {
		t.Fatal("old payload accepted after replacement")
	}
	if _, ok := c.GetConnection(device, newID); !ok {
		t.Fatal("new connection lost")
	}
	if err := c.WriteTask(device, newID, []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	c.CloseAll()
}
