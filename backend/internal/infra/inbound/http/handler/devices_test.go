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
func (f fakeDeviceServiceInterface) EditDevice(ctx context.Context, id, userID uuid.UUID, isActive *bool, defaultSimID *string, name *string, queueCapacity *int32, balancerWeight *int32) (bool, error) {
	return false, nil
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

type fakeSmsDispatcher struct {
	dispatchedFor []uuid.UUID
}

func (f *fakeSmsDispatcher) DispatchForUser(ctx context.Context, userID uuid.UUID) {
	f.dispatchedFor = append(f.dispatchedFor, userID)
}

// Триггеры 4 и 5 (§5) на этом этаже сводятся к одному: позвать проход тогда и только
// тогда, когда DeviceService сказал, что изменение освободило места. САМИ переходы
// (false→true, рост ёмкости) — его дело и покрыты в service/device_test.go; хендлеру
// решать нечего, иначе правило §5 жило бы в двух слоях сразу.
func TestDevicesHandler_EditDevice_DispatchesOnServiceDecision(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, dispatchNeeded := range []bool{true, false} {
		deviceID, userID := uuid.New(), uuid.New()
		dispatcher := &fakeSmsDispatcher{}
		svc := &capturingDeviceService{
			fakeDeviceServiceInterface: fakeDeviceServiceInterface{device: &entity.Device{ID: deviceID, UserID: &userID}},
			dispatchNeeded:             dispatchNeeded,
		}
		h := NewDevicesHandler(svc, &spyPublisher{}, dispatcher, "", zap.NewNop())

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPatch, "/devices/"+deviceID.String(), strings.NewReader(`{"is_active":true}`))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("device_id", deviceID)
		c.Set("user_id", userID)

		h.EditDevice(c)
		c.Writer.WriteHeaderNow()

		if w.Code != http.StatusNoContent {
			t.Fatalf("dispatchNeeded=%v: expected 204, got %d", dispatchNeeded, w.Code)
		}
		if got := len(dispatcher.dispatchedFor) == 1; got != dispatchNeeded {
			t.Fatalf("dispatchNeeded=%v: dispatch called=%v", dispatchNeeded, got)
		}
		if dispatchNeeded && dispatcher.dispatchedFor[0] != userID {
			t.Fatalf("dispatched for %s, want %s", dispatcher.dispatchedFor[0], userID)
		}
	}
}

func TestDeviceToResponse_IncludesOnlineInstanceID(t *testing.T) {
	instanceID := "instance-a"
	d := &entity.Device{ID: uuid.New(), OnlineInstanceID: &instanceID}

	resp := deviceToResponse(d)

	if resp.OnlineInstanceID == nil || *resp.OnlineInstanceID != instanceID {
		t.Fatalf("expected online_instance_id=%s, got %v", instanceID, resp.OnlineInstanceID)
	}
}
