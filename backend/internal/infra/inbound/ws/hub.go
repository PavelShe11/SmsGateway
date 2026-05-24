package ws

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"go.uber.org/zap"
)

type HubSmsService interface {
	FindPendingForDevice(ctx context.Context, userID, deviceID uuid.UUID) (*entity.Sms, error)
}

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
	mu     sync.RWMutex
	conns  map[uuid.UUID]*connEntry
	smsSvc HubSmsService
	log    *zap.Logger
}

func NewHub(smsSvc HubSmsService, log *zap.Logger) *Hub {
	return &Hub{
		conns:  make(map[uuid.UUID]*connEntry),
		smsSvc: smsSvc,
		log:    log.Named("ws-hub"),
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

func (h *Hub) SendNextSmsForUser(ctx context.Context, userID uuid.UUID) {
	h.mu.RLock()
	var devices []*entity.Device
	for _, entry := range h.conns {
		if entry.device.UserID == userID {
			devices = append(devices, entry.device)
		}
	}
	h.mu.RUnlock()

	for _, device := range devices {
		h.SendNextSms(ctx, device)
	}
}

func (h *Hub) SendNextSms(ctx context.Context, device *entity.Device) {
	if !device.IsActive {
		return
	}

	h.mu.RLock()
	entry, ok := h.conns[device.ID]
	h.mu.RUnlock()
	if !ok {
		return
	}

	sms, err := h.smsSvc.FindPendingForDevice(ctx, device.UserID, device.ID)
	if err != nil {
		return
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
		h.log.Error("marshal task:send_sms failed", zap.Error(err))
		return
	}

	if err := entry.send(payload); err != nil {
		h.log.Warn("write task:send_sms failed", zap.String("device_id", device.ID.String()), zap.Error(err))
		return
	}

	h.log.Info("task:send_sms sent", zap.String("sms_id", sms.ID.String()), zap.String("device_id", device.ID.String()))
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
