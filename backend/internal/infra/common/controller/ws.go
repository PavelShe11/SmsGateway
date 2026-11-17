package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common/metrics"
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
type EventHandler func(ctx context.Context, deviceID, connID uuid.UUID, data json.RawMessage)

type wsConn struct {
	conn    *websocket.Conn
	userID  uuid.UUID
	connID  uuid.UUID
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
func (ws *Ws) On(event string, h EventHandler) *Ws {
	ws.handlers[event] = h
	return ws
}

func (ws *Ws) Register(deviceID uuid.UUID, conn *websocket.Conn, userID, connID uuid.UUID) {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	if old := ws.conns[deviceID]; old != nil {
		old.conn.Close()
	}
	ws.conns[deviceID] = &wsConn{conn: conn, userID: userID, connID: connID}
}

// Disconnect закрывает и удаляет соединение устройства. Если conn != nil,
// действие применяется только если это именно оно сейчас зарегистрировано за
// deviceID — защита от гонки, когда старое соединение узнаёт о своей смерти
// позже, чем новое успевает переподключиться. Если conn == nil, текущая
// запись удаляется безусловно — для случаев, когда разрыв обязателен по
// бизнес-причине независимо от того, какое соединение сейчас висит (напр.
// unbind устройства).
func (ws *Ws) Disconnect(deviceID uuid.UUID, conn *websocket.Conn) bool {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	entry, ok := ws.conns[deviceID]
	if !ok || (conn != nil && entry.conn != conn) {
		return false
	}
	entry.conn.Close()
	delete(ws.conns, deviceID)
	if conn == nil {
		ws.log.Info("ws forced close", zap.String("device_id", deviceID.String()), zap.String("conn_id", entry.connID.String()), zap.String("reason", "kick"))
	}
	return true
}

// Kick — Disconnect(deviceID, nil) для вызывающих слоёв (service), которым по
// архитектуре не положено знать транспортный тип *websocket.Conn.
func (ws *Ws) Kick(deviceID uuid.UUID) {
	ws.Disconnect(deviceID, nil)
}

// Get возвращает userID, за которым числится текущее соединение устройства.
// Не источник данных о самом устройстве — за этим в репозиторий.
// Count — число открытых соединений на этом инстансе.
func (ws *Ws) Count() int {
	ws.mu.RLock()
	defer ws.mu.RUnlock()
	return len(ws.conns)
}

func (ws *Ws) Get(deviceID uuid.UUID) (uuid.UUID, bool) {
	ws.mu.RLock()
	defer ws.mu.RUnlock()
	entry, ok := ws.conns[deviceID]
	if !ok {
		return uuid.Nil, false
	}
	return entry.userID, true
}

// Connection — устройство и идентичность его соединения, достаточные, чтобы снять
// устройство с онлайна тем же фенсингом, каким его туда поставили, и уведомить
// владельца об изменении.
type Connection struct {
	DeviceID uuid.UUID
	ConnID   uuid.UUID
	UserID   uuid.UUID
}

// CloseAll закрывает все соединения инстанса и опустошает реестр, возвращая то, что
// в нём было. Вызывается один раз при остановке; после него Write отвечает
// «device not connected», как для любого неподключённого устройства.
func (ws *Ws) CloseAll() []Connection {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	out := make([]Connection, 0, len(ws.conns))
	for deviceID, entry := range ws.conns {
		entry.conn.Close()
		ws.log.Info("ws forced close", zap.String("device_id", deviceID.String()), zap.String("conn_id", entry.connID.String()), zap.String("reason", "shutdown"))
		out = append(out, Connection{DeviceID: deviceID, ConnID: entry.connID, UserID: entry.userID})
	}
	ws.conns = make(map[uuid.UUID]*wsConn)
	return out
}

func (ws *Ws) entry(deviceID uuid.UUID) (*wsConn, bool) {
	ws.mu.RLock()
	defer ws.mu.RUnlock()
	entry, ok := ws.conns[deviceID]
	return entry, ok
}

// Write — единственная точка, откуда в сокет пишут произвольные байты
// (используется sender.Ws). gorilla's WriteMessage может паниковать вместо
// ошибки на соединении, не завершившем handshake — recover здесь превращает
// это в обычную ошибку записи.
func (ws *Ws) Write(deviceID uuid.UUID, payload []byte) (err error) {
	entry, ok := ws.entry(deviceID)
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
func (ws *Ws) writePing(deviceID, connID uuid.UUID) error {
	entry, ok := ws.entry(deviceID)
	if !ok || entry.connID != connID {
		return fmt.Errorf("device not connected")
	}
	entry.writeMu.Lock()
	defer entry.writeMu.Unlock()
	return entry.conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(writeDeadline))
}

// Serve владеет полным циклом чтения одного соединения: keepalive-пинг +
// блокирующий read loop с диспетчеризацией по обработчикам, зарегистрированным
// через On. Возвращается, когда чтение обрывается.
func (ws *Ws) Serve(ctx context.Context, deviceID uuid.UUID, conn *websocket.Conn, connID uuid.UUID) {
	log := ws.log.With(zap.String("device_id", deviceID.String()), zap.String("conn_id", connID.String()))
	stop := make(chan struct{})
	go ws.pingLoop(deviceID, connID, stop, log)

	ws.readLoop(ctx, conn, deviceID, connID, log)
	close(stop)
}

func (ws *Ws) pingLoop(deviceID, connID uuid.UUID, stop <-chan struct{}, log *zap.Logger) {
	ticker := time.NewTicker(pingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			if err := ws.writePing(deviceID, connID); err != nil {
				log.Warn("ws ping failed", zap.Error(err))
				return
			}
		case <-stop:
			return
		}
	}
}

func (ws *Ws) readLoop(ctx context.Context, conn *websocket.Conn, deviceID, connID uuid.UUID, log *zap.Logger) {
	var lastPong time.Time
	conn.SetReadDeadline(time.Now().Add(pongWait))
	conn.SetPongHandler(func(string) error {
		lastPong = time.Now()
		conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		_, raw, err := conn.ReadMessage()
		if err != nil {
			fields := []zap.Field{zap.Error(err), zap.Bool("pong_received", !lastPong.IsZero())}
			if !lastPong.IsZero() {
				fields = append(fields, zap.Duration("since_last_pong", time.Since(lastPong)))
			}
			log.Info("ws read closed", fields...)
			return
		}

		var msg Message
		if err := json.Unmarshal(raw, &msg); err != nil {
			ws.log.Warn("invalid ws message", zap.Error(err))
			continue
		}

		h, ok := ws.handlers[msg.Event]
		if !ok {
			// Метка — только для известных типов: имя события приходит от клиента, и без
			// этого любой агент мог бы раздуть число рядов в Prometheus.
			metrics.WsEvents.WithLabelValues("unknown").Inc()
			ws.log.Warn("unknown ws event", zap.String("event", msg.Event))
			continue
		}
		metrics.WsEvents.WithLabelValues(msg.Event).Inc()
		if _, ok := ws.GetConnection(deviceID, connID); ok {
			h(ctx, deviceID, connID, msg.Data)
		}
	}
}

// GetConnection resolves an event only for the registered generation.
func (ws *Ws) GetConnection(deviceID, connID uuid.UUID) (uuid.UUID, bool) {
	ws.mu.RLock()
	defer ws.mu.RUnlock()
	entry, ok := ws.conns[deviceID]
	if !ok || entry.connID != connID {
		return uuid.Nil, false
	}
	return entry.userID, true
}

func (ws *Ws) CloseConnection(deviceID, connID uuid.UUID) bool {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	entry, ok := ws.conns[deviceID]
	if !ok || entry.connID != connID {
		return false
	}
	entry.conn.Close()
	delete(ws.conns, deviceID)
	return true
}

// DeliveryConnection captures the generation before loading delivery work.
func (ws *Ws) DeliveryConnection(deviceID uuid.UUID) (uuid.UUID, uuid.UUID, bool) {
	ws.mu.RLock()
	defer ws.mu.RUnlock()
	entry, ok := ws.conns[deviceID]
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}
	return entry.userID, entry.connID, true
}

// WriteTask never redirects a payload selected for an older connection.
func (ws *Ws) WriteTask(deviceID, connID uuid.UUID, payload []byte) (err error) {
	entry, ok := ws.entry(deviceID)
	if !ok {
		return fmt.Errorf("device not connected")
	}
	entry.writeMu.Lock()
	defer entry.writeMu.Unlock()
	ws.mu.RLock()
	defer ws.mu.RUnlock()
	if ws.conns[deviceID] != entry || entry.connID != connID {
		return fmt.Errorf("stale device connection")
	}
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("write panic: %v", r)
		}
	}()
	_ = entry.conn.SetWriteDeadline(time.Now().Add(writeDeadline))
	return entry.conn.WriteMessage(websocket.TextMessage, payload)
}
