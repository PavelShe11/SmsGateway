package ws

import (
	"fmt"
	"sync"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"go.uber.org/zap"
)

type connEntry struct {
	conn    *websocket.Conn
	device  *entity.Device
	writeMu sync.Mutex
}

func (e *connEntry) send(data []byte) error {
	e.writeMu.Lock()
	defer e.writeMu.Unlock()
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

func (h *Hub) Register(deviceID uuid.UUID, conn *websocket.Conn, device *entity.Device) {
	h.mu.Lock()
	h.conns[deviceID] = &connEntry{conn: conn, device: device}
	h.mu.Unlock()
}

func (h *Hub) Unregister(deviceID uuid.UUID) {
	h.mu.Lock()
	delete(h.conns, deviceID)
	h.mu.Unlock()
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
	h.log.Info("SendDeviceState", zap.String("device_id", deviceID.String()), zap.Bool("is_active", isActive), zap.Bool("device_online", ok))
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
