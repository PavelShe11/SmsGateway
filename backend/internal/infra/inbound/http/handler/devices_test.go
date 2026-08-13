package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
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
func (f fakeDeviceServiceInterface) EditDevice(ctx context.Context, id, userID uuid.UUID, isActive *bool, defaultSimID *string, name *string) error {
	return nil
}
func (f fakeDeviceServiceInterface) UnbindDevice(ctx context.Context, id, userID uuid.UUID) error {
	return nil
}
func (f fakeDeviceServiceInterface) CreateBindingSession(ctx context.Context, userID uuid.UUID) (*entity.DeviceBindingSession, error) {
	return nil, nil
}
func (f fakeDeviceServiceInterface) BindDeviceByID(ctx context.Context, bindingID uuid.UUID, name, androidID string) (*entity.Device, string, error) {
	return nil, "", nil
}

type fakeDeviceSender struct {
	restartCalledFor uuid.UUID
	restartResult    bool
}

func (f *fakeDeviceSender) SendRestartCommand(deviceID uuid.UUID) bool {
	f.restartCalledFor = deviceID
	return f.restartResult
}
func (f *fakeDeviceSender) SendDeviceState(deviceID uuid.UUID, isActive bool) {}

type fakeSmsDispatcher struct {
	dispatchedFor []uuid.UUID
}

func (f *fakeSmsDispatcher) DispatchNextSmsForUser(ctx context.Context, userID uuid.UUID) {
	f.dispatchedFor = append(f.dispatchedFor, userID)
}

func TestDevicesHandler_RestartDevice_DeviceOnline_Returns204(t *testing.T) {
	gin.SetMode(gin.TestMode)
	deviceID, userID := uuid.New(), uuid.New()
	sender := &fakeDeviceSender{restartResult: true}
	h := NewDevicesHandler(
		fakeDeviceServiceInterface{device: &entity.Device{ID: deviceID, UserID: &userID}},
		sender,
		&fakeSmsDispatcher{},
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
		fakeDeviceServiceInterface{device: &entity.Device{ID: deviceID, UserID: &userID}},
		sender,
		&fakeSmsDispatcher{},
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

// Триггер 4 (docs/sms-dispatch-design.md §5): бэклог раздаётся только на переходе
// is_active false → true, не на каждом PATCH с is_active: true.
func TestDevicesHandler_EditDevice_DispatchesOnlyOnActivation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		body         string
		wasActive    bool
		wantDispatch bool
	}{
		{`{"is_active":true}`, false, true},
		{`{"is_active":true}`, true, false},
		{`{"is_active":false}`, true, false},
		{`{"name":"phone"}`, false, false},
	} {
		deviceID, userID := uuid.New(), uuid.New()
		dispatcher := &fakeSmsDispatcher{}
		h := NewDevicesHandler(
			fakeDeviceServiceInterface{device: &entity.Device{ID: deviceID, UserID: &userID, IsActive: tc.wasActive}},
			&fakeDeviceSender{},
			dispatcher,
			"",
			zap.NewNop(),
		)

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPatch, "/devices/"+deviceID.String(), strings.NewReader(tc.body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("device_id", deviceID)
		c.Set("user_id", userID)

		h.EditDevice(c)
		c.Writer.WriteHeaderNow()

		if w.Code != http.StatusNoContent {
			t.Fatalf("%s (was_active=%v): expected 204, got %d", tc.body, tc.wasActive, w.Code)
		}
		if got := len(dispatcher.dispatchedFor) == 1; got != tc.wantDispatch {
			t.Fatalf("%s (was_active=%v): dispatch called=%v, want %v", tc.body, tc.wasActive, got, tc.wantDispatch)
		}
		if tc.wantDispatch && dispatcher.dispatchedFor[0] != userID {
			t.Fatalf("%s: dispatched for %s, want %s", tc.body, dispatcher.dispatchedFor[0], userID)
		}
	}
}
