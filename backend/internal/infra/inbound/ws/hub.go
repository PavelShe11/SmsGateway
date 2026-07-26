package ws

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
	pingInterval = 25 * time.Second
	pongWait     = 35 * time.Second
)

type wsMessage struct {
	Event string          `json:"event"`
	Data  json.RawMessage `json:"data"`
}

func marshalEvent(event string, data any) ([]byte, error) {
	payload, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	return json.Marshal(wsMessage{Event: event, Data: payload})
}

type connEntry struct {
	conn    *websocket.Conn
	device  *entity.Device
	writeMu sync.Mutex
}

// send is the single choke point every outbound write goes through
// (SendConfig, SendDeviceState, SendSmsTask, SendRestartCommand). gorilla's
// WriteMessage can panic instead of erroring out on a conn that never
// completed a handshake (e.g. its internal BufferPool is a nil interface) —
// recover here so a bad conn degrades to a logged write failure everywhere,
// not a crashed connection goroutine in one specific caller.
func (e *connEntry) send(data []byte) (err error) {
	e.writeMu.Lock()
	defer e.writeMu.Unlock()
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("write panic: %v", r)
		}
	}()
	_ = e.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return e.conn.WriteMessage(websocket.TextMessage, data)
}

func (e *connEntry) sendPing() error {
	e.writeMu.Lock()
	defer e.writeMu.Unlock()
	return e.conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(10*time.Second))
}

type Hub struct {
	mu    sync.RWMutex
	conns map[uuid.UUID]*connEntry
	log   *zap.Logger
}

func NewHub(log *zap.Logger) *Hub {
	return &Hub{
		conns: make(map[uuid.UUID]*connEntry),
		log:   log.Named("ws-hub"),
	}
}

// Register регистрирует соединение устройства и сразу же пушит ему текущую
// конфигурацию и состояние активности — раньше это были три отдельных вызова
// из ws/handler.go, теперь единая точка входа гарантирует, что подключившееся
// устройство не может получить одно без другого.
func (h *Hub) Register(deviceID uuid.UUID, conn *websocket.Conn, device *entity.Device, panelURL, version string) {
	h.mu.Lock()
	h.conns[deviceID] = &connEntry{conn: conn, device: device}
	h.mu.Unlock()

	h.SendConfig(deviceID, panelURL, version)
	h.SendDeviceState(deviceID, device.IsActive)
}

func (h *Hub) Unregister(deviceID uuid.UUID) {
	h.mu.Lock()
	delete(h.conns, deviceID)
	h.mu.Unlock()
}

// unregisterIfCurrent удаляет регистрацию только если в conns всё ещё лежит
// именно это соединение. WHY: без этой проверки быстрый реконнект мог бы
// потерять online-статус — старое соединение узнаёт о своей смерти позже, чем
// новое успевает зарегистрироваться, и наивный Unregister(deviceID) снёс бы
// уже актуальную запись.
func (h *Hub) unregisterIfCurrent(deviceID uuid.UUID, conn *websocket.Conn) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	entry, ok := h.conns[deviceID]
	if !ok || entry.conn != conn {
		return false
	}
	delete(h.conns, deviceID)
	return true
}

func (h *Hub) Disconnect(deviceID uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	entry, ok := h.conns[deviceID]
	if !ok {
		return
	}
	entry.conn.Close()
	delete(h.conns, deviceID)
}

func (h *Hub) SendRestartCommand(deviceID uuid.UUID) bool {
	h.mu.RLock()
	_, ok := h.conns[deviceID]
	h.mu.RUnlock()
	if !ok {
		return false
	}

	payload, err := marshalEvent("command:restart", nil)
	if err != nil {
		h.log.Error("marshal command:restart failed", zap.Error(err))
		return false
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	entry, ok := h.conns[deviceID]
	if !ok {
		return false
	}
	if err := entry.send(payload); err != nil {
		h.log.Warn("write command:restart failed", zap.String("device_id", deviceID.String()), zap.Error(err))
		return false
	}
	return true
}

func (h *Hub) ConnectedDevicesForUser(userID uuid.UUID) []*entity.Device {
	h.mu.RLock()
	defer h.mu.RUnlock()
	var devices []*entity.Device
	for _, entry := range h.conns {
		if entry.device.UserID == userID {
			devices = append(devices, entry.device)
		}
	}
	return devices
}

func (h *Hub) SendSmsTask(deviceID uuid.UUID, sms *entity.Sms) error {
	h.mu.RLock()
	entry, ok := h.conns[deviceID]
	h.mu.RUnlock()
	if !ok {
		return fmt.Errorf("device not connected")
	}

	toSim := int32(-2)
	if sms.ToSimSlot != nil {
		toSim = *sms.ToSimSlot
	}
	simID := ""
	if sms.SimID != nil {
		simID = sms.SimID.String()
	}

	payload, err := marshalEvent("task:send_sms", map[string]any{
		"sms_id":       sms.ID.String(),
		"message":      sms.Message,
		"phone_number": sms.PhoneNumber,
		"to_sim":       toSim,
		"sim_id":       simID,
	})
	if err != nil {
		return err
	}
	return entry.send(payload)
}

func (h *Hub) SendPing(deviceID uuid.UUID) error {
	h.mu.RLock()
	entry, ok := h.conns[deviceID]
	h.mu.RUnlock()
	if !ok {
		return fmt.Errorf("device not connected")
	}
	return entry.sendPing()
}

func (h *Hub) SendConfig(deviceID uuid.UUID, panelURL, version string) {
	h.mu.RLock()
	entry, ok := h.conns[deviceID]
	h.mu.RUnlock()
	if !ok {
		return
	}

	payload, err := marshalEvent("server:config", map[string]any{
		"panel_url": panelURL,
		"version":   version,
	})
	if err != nil {
		h.log.Error("marshal server:config failed", zap.Error(err))
		return
	}

	if err := entry.send(payload); err != nil {
		h.log.Warn("send server:config failed", zap.String("device_id", deviceID.String()), zap.Error(err))
	}
}

func (h *Hub) SendDeviceState(deviceID uuid.UUID, isActive bool) {
	h.mu.RLock()
	entry, ok := h.conns[deviceID]
	h.mu.RUnlock()
	if !ok {
		return
	}

	payload, err := marshalEvent("server:device_state", map[string]any{
		"is_active": isActive,
	})
	if err != nil {
		h.log.Error("marshal server:device_state failed", zap.Error(err))
		return
	}

	if err := entry.send(payload); err != nil {
		h.log.Warn("send server:device_state failed", zap.String("device_id", deviceID.String()), zap.Error(err))
	}
}

// Serve владеет полным циклом соединения устройства: регистрация, начальные
// push'и (внутри Register), keepalive, чтение входящих сообщений и корректное
// отключение. Блокируется, пока соединение живо. onStateChange вызывается
// с true сразу после регистрации и с false после отключения — ровно так же,
// как раньше ws/handler.go дважды вызывал DeviceService.SetOnline напрямую.
// Что именно делает onStateChange (в т.ч. диспетч SMS) — забота вызывающего,
// Hub об этом не знает.
func (h *Hub) Serve(ctx context.Context, device *entity.Device, conn *websocket.Conn, panelURL, version string, router *Router, onStateChange func(ctx context.Context, isOnline bool)) {
	h.Register(device.ID, conn, device, panelURL, version)
	h.log.Info("device connected", zap.String("device_id", device.ID.String()))
	onStateChange(ctx, true)

	stop := make(chan struct{})
	go h.pingLoop(device.ID, stop)

	h.readLoop(ctx, conn, device.ID, router)
	close(stop)

	if h.unregisterIfCurrent(device.ID, conn) {
		h.log.Info("device disconnected", zap.String("device_id", device.ID.String()))
		onStateChange(ctx, false)
	}
}

func (h *Hub) pingLoop(deviceID uuid.UUID, stop <-chan struct{}) {
	ticker := time.NewTicker(pingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			if err := h.SendPing(deviceID); err != nil {
				return
			}
		case <-stop:
			return
		}
	}
}

func (h *Hub) readLoop(ctx context.Context, conn *websocket.Conn, deviceID uuid.UUID, router *Router) {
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

		var msg wsMessage
		if err := json.Unmarshal(raw, &msg); err != nil {
			h.log.Warn("invalid ws message", zap.Error(err))
			continue
		}

		router.Route(ctx, deviceID, msg)
	}
}
