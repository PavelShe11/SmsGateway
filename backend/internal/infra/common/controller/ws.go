package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"go.uber.org/zap"
)

const (
	writeDeadline = 10 * time.Second
	pongWait      = 35 * time.Second
	pingInterval  = 25 * time.Second
)

// Message — конверт WS-протокола: {"event":"...","data":{...}}.
type Message struct {
	Event string          `json:"event"`
	Data  json.RawMessage `json:"data"`
}

// EventHandler — обработчик конкретного входящего WS-события.
type EventHandler func(ctx context.Context, deviceID uuid.UUID, data json.RawMessage)

type wsConn struct {
	conn    *websocket.Conn
	device  *entity.Device
	writeMu sync.Mutex
}

// Ws — нейтральный слой между sender.Ws (outbound) и WsRouter
// (inbound): реестр подключений, сырая запись и диспетчеризация входящих
// событий по обработчикам, зарегистрированным через On (аналог того, как
// http.Router диспетчеризует запросы по хендлерам через g.GET/g.POST — только
// On/Serve здесь работают в контексте WS, а не HTTP). Не знает ни о бизнес-
// логике, ни о том, что слать при коннекте.
type Ws struct {
	mu       sync.RWMutex
	conns    map[uuid.UUID]*wsConn
	handlers map[string]EventHandler
	log      *zap.Logger
}

func NewWs(log *zap.Logger) *Ws {
	return &Ws{
		conns:    make(map[uuid.UUID]*wsConn),
		handlers: make(map[string]EventHandler),
		log:      log.Named("ws-controller"),
	}
}

// On регистрирует обработчик входящего события. WsRouter вызывает это в
// своём конструкторе для каждого события, которое умеет обрабатывать.
func (c *Ws) On(event string, h EventHandler) *Ws {
	c.handlers[event] = h
	return c
}

func (c *Ws) Register(deviceID uuid.UUID, ws *websocket.Conn, device *entity.Device) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.conns[deviceID] = &wsConn{conn: ws, device: device}
}

func (c *Ws) Unregister(deviceID uuid.UUID) {
	c.mu.Lock()
	delete(c.conns, deviceID)
	c.mu.Unlock()
}

// UnregisterIfCurrent удаляет регистрацию, только если в conns всё ещё лежит
// именно это соединение. WHY: без этой проверки быстрый реконнект мог бы
// потерять online-статус — старое соединение узнаёт о своей смерти позже, чем
// новое успевает зарегистрироваться, и наивный Unregister(deviceID) снёс бы
// уже актуальную запись.
func (c *Ws) UnregisterIfCurrent(deviceID uuid.UUID, ws *websocket.Conn) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.conns[deviceID]
	if !ok || entry.conn != ws {
		return false
	}
	delete(c.conns, deviceID)
	return true
}

func (c *Ws) Get(deviceID uuid.UUID) (*entity.Device, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	entry, ok := c.conns[deviceID]
	if !ok {
		return nil, false
	}
	return entry.device, true
}

func (c *Ws) Disconnect(deviceID uuid.UUID) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.conns[deviceID]
	if !ok {
		return
	}
	entry.conn.Close()
	delete(c.conns, deviceID)
}

func (c *Ws) ConnectedDevicesForUser(userID uuid.UUID) []*entity.Device {
	c.mu.RLock()
	defer c.mu.RUnlock()
	var devices []*entity.Device
	for _, entry := range c.conns {
		if entry.device.UserID == userID {
			devices = append(devices, entry.device)
		}
	}
	return devices
}

func (c *Ws) entry(deviceID uuid.UUID) (*wsConn, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	entry, ok := c.conns[deviceID]
	return entry, ok
}

// Write — единственная точка, откуда в сокет пишут произвольные байты
// (используется sender.Ws). gorilla's WriteMessage может паниковать вместо
// ошибки на соединении, не завершившем handshake — recover здесь превращает
// это в обычную ошибку записи.
func (c *Ws) Write(deviceID uuid.UUID, payload []byte) (err error) {
	entry, ok := c.entry(deviceID)
	if !ok {
		return fmt.Errorf("device not connected")
	}
	entry.writeMu.Lock()
	defer entry.writeMu.Unlock()
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("write panic: %v", r)
		}
	}()
	_ = entry.conn.SetWriteDeadline(time.Now().Add(writeDeadline))
	return entry.conn.WriteMessage(websocket.TextMessage, payload)
}

// writePing — приватный, используется только собственной ping-петлёй ниже.
// Наружу (sender.Ws и т.д.) больше не отдаётся — снаружи пинговать некому.
func (c *Ws) writePing(deviceID uuid.UUID) error {
	entry, ok := c.entry(deviceID)
	if !ok {
		return fmt.Errorf("device not connected")
	}
	entry.writeMu.Lock()
	defer entry.writeMu.Unlock()
	return entry.conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(writeDeadline))
}

// Serve владеет полным циклом чтения одного соединения: keepalive-пинг +
// блокирующий read loop с диспетчеризацией по обработчикам, зарегистрированным
// через On. Возвращается, когда чтение обрывается.
func (c *Ws) Serve(ctx context.Context, deviceID uuid.UUID, conn *websocket.Conn) {
	stop := make(chan struct{})
	go c.pingLoop(deviceID, stop)

	c.readLoop(ctx, conn, deviceID)
	close(stop)
}

func (c *Ws) pingLoop(deviceID uuid.UUID, stop <-chan struct{}) {
	ticker := time.NewTicker(pingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			if err := c.writePing(deviceID); err != nil {
				return
			}
		case <-stop:
			return
		}
	}
}

func (c *Ws) readLoop(ctx context.Context, conn *websocket.Conn, deviceID uuid.UUID) {
	conn.SetReadDeadline(time.Now().Add(pongWait))
	conn.SetPongHandler(func(string) error {
		conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		_, raw, err := conn.ReadMessage()
		if err != nil {
			return
		}

		var msg Message
		if err := json.Unmarshal(raw, &msg); err != nil {
			c.log.Warn("invalid ws message", zap.Error(err))
			continue
		}

		h, ok := c.handlers[msg.Event]
		if !ok {
			c.log.Warn("unknown ws event", zap.String("event", msg.Event))
			continue
		}
		h(ctx, deviceID, msg.Data)
	}
}
