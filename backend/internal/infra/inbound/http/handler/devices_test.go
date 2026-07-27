package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type fakeDeviceServiceInterface struct {
	device *entity.Device
}

func (f fakeDeviceServiceInterface) ListDevices(ctx context.Context, userID uuid.UUID) ([]*entity.Device, error) {
	return nil, nil
}
func (f fakeDeviceServiceInterface) GetByID(ctx context.Context, id, userID uuid.UUID) (*entity.Device, error) {
	return f.device, nil
}
func (f fakeDeviceServiceInterface) EditDevice(ctx context.Context, id, userID uuid.UUID, isActive *bool, toSim *int32, smsDelay *int32, name *string) error {
	return nil
}
func (f fakeDeviceServiceInterface) DeleteDevice(ctx context.Context, id, userID uuid.UUID) error {
	return nil
}
func (f fakeDeviceServiceInterface) CreateBindingSession(ctx context.Context, userID uuid.UUID) (*entity.DeviceBindingSession, error) {
	return nil, nil
}
func (f fakeDeviceServiceInterface) BindDeviceByID(ctx context.Context, bindingID uuid.UUID, name, androidID string) (*entity.Device, string, error) {
	return nil, "", nil
}

type fakeDeviceHub struct{}

func (fakeDeviceHub) Unregister(uuid.UUID) {}

type fakeDeviceSender struct {
	restartCalledFor uuid.UUID
	restartResult    bool
}

func (f *fakeDeviceSender) SendRestartCommand(deviceID uuid.UUID) bool {
	f.restartCalledFor = deviceID
	return f.restartResult
}
func (f *fakeDeviceSender) SendDeviceState(deviceID uuid.UUID, isActive bool) {}

func TestDevicesHandler_RestartDevice_DeviceOnline_Returns204(t *testing.T) {
	gin.SetMode(gin.TestMode)
	deviceID, userID := uuid.New(), uuid.New()
	sender := &fakeDeviceSender{restartResult: true}
	h := NewDevicesHandler(
		fakeDeviceServiceInterface{device: &entity.Device{ID: deviceID, UserID: userID}},
		fakeDeviceHub{},
		sender,
		nil,
		"",
		zap.NewNop(),
	)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/devices/"+deviceID.String()+"/restart", nil)
	c.Set("device_id", deviceID)
	c.Set("user_id", userID)

	h.RestartDevice(c)
	c.Writer.WriteHeaderNow() // flush gin's buffered status (no body write happens on the 204 path)

	if w.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", w.Code)
	}
	if sender.restartCalledFor != deviceID {
		t.Fatalf("expected SendRestartCommand called for %s, got %s", deviceID, sender.restartCalledFor)
	}
}

func TestDevicesHandler_RestartDevice_DeviceOffline_Returns409(t *testing.T) {
	gin.SetMode(gin.TestMode)
	deviceID, userID := uuid.New(), uuid.New()
	sender := &fakeDeviceSender{restartResult: false}
	h := NewDevicesHandler(
		fakeDeviceServiceInterface{device: &entity.Device{ID: deviceID, UserID: userID}},
		fakeDeviceHub{},
		sender,
		nil,
		"",
		zap.NewNop(),
	)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/devices/"+deviceID.String()+"/restart", nil)
	c.Set("device_id", deviceID)
	c.Set("user_id", userID)

	h.RestartDevice(c)

	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d", w.Code)
	}
}
