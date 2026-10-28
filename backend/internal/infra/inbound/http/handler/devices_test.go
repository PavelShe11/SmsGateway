package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type fakeDeviceServiceInterface struct {
	device           *entity.Device
	bindingSession   *entity.DeviceBindingSession
	bindingStatus    *entity.DeviceBindingSession
	bindingStatusErr error
}

func (f fakeDeviceServiceInterface) ListDevices(ctx context.Context, userID uuid.UUID) ([]*entity.Device, error) {
	return nil, nil
}
func (f fakeDeviceServiceInterface) ListDevicesPage(ctx context.Context, userID uuid.UUID, status, search string, page, pageSize int32) (service.DevicePage, error) {
	return service.DevicePage{}, nil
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
	return f.bindingSession, nil
}
func (f fakeDeviceServiceInterface) GetBindingStatus(ctx context.Context, userID, sessionID uuid.UUID) (*entity.DeviceBindingSession, error) {
	return f.bindingStatus, f.bindingStatusErr
}
func (f fakeDeviceServiceInterface) BindDeviceByID(ctx context.Context, bindingID uuid.UUID, name, androidID string) (*entity.Device, string, []uuid.UUID, error) {
	return nil, "", nil, nil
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

func TestDevicesHandler_CreateConnectLink_ReturnsSessionID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	sessionID := uuid.New()
	svc := fakeDeviceServiceInterface{
		bindingSession: &entity.DeviceBindingSession{ID: sessionID, ExpiresAt: time.Now().Add(time.Minute)},
	}
	h := NewDevicesHandler(svc, &spyPublisher{}, &fakeSmsDispatcher{}, "", zap.NewNop())

	g := gin.New()
	g.POST("/devices/connect-link", func(c *gin.Context) {
		c.Set("user_id", uuid.New())
		h.CreateConnectLink(c)
	})
	w := httptest.NewRecorder()
	g.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/devices/connect-link", nil))

	var resp connectLinkResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.SessionID != sessionID.String() {
		t.Fatalf("got session_id %q, want %q", resp.SessionID, sessionID.String())
	}
}

func TestDevicesHandler_GetConnectLinkStatus(t *testing.T) {
	gin.SetMode(gin.TestMode)
	sessionID, deviceID := uuid.New(), uuid.New()
	cases := []struct {
		name       string
		session    *entity.DeviceBindingSession
		err        error
		path       string
		wantCode   int
		wantStatus string
		wantDevice string
	}{
		{"pending", &entity.DeviceBindingSession{ID: sessionID}, nil, sessionID.String(), http.StatusOK, "pending", ""},
		{"bound", &entity.DeviceBindingSession{ID: sessionID, BoundDeviceID: &deviceID}, nil, sessionID.String(), http.StatusOK, "bound", deviceID.String()},
		{"foreign or missing", nil, apperr.ErrNotFound, sessionID.String(), http.StatusNotFound, "", ""},
		{"malformed id", nil, nil, "not-a-uuid", http.StatusNotFound, "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := fakeDeviceServiceInterface{bindingStatus: tc.session, bindingStatusErr: tc.err}
			h := NewDevicesHandler(svc, &spyPublisher{}, &fakeSmsDispatcher{}, "", zap.NewNop())
			g := gin.New()
			g.GET("/devices/connect-link/:session_id", func(c *gin.Context) {
				c.Set("user_id", uuid.New())
				h.GetConnectLinkStatus(c)
			})
			w := httptest.NewRecorder()
			g.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/devices/connect-link/"+tc.path, nil))

			if w.Code != tc.wantCode {
				t.Fatalf("code = %d, want %d", w.Code, tc.wantCode)
			}
			if tc.wantCode != http.StatusOK {
				return
			}
			var resp connectLinkStatusResponse
			if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if resp.Status != tc.wantStatus {
				t.Fatalf("status = %q, want %q", resp.Status, tc.wantStatus)
			}
			if tc.wantDevice == "" && resp.DeviceID != nil {
				t.Fatalf("device_id must be absent while pending, got %v", *resp.DeviceID)
			}
			if tc.wantDevice != "" && (resp.DeviceID == nil || *resp.DeviceID != tc.wantDevice) {
				t.Fatalf("device_id = %v, want %s", resp.DeviceID, tc.wantDevice)
			}
		})
	}
}

func TestDevicesHandler_GetConnectLinkStatus_RequiresSession(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewDevicesHandler(fakeDeviceServiceInterface{}, &spyPublisher{}, &fakeSmsDispatcher{}, "", zap.NewNop())
	g := gin.New()
	g.GET("/devices/connect-link/:session_id", h.GetConnectLinkStatus)
	w := httptest.NewRecorder()

	g.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/devices/connect-link/"+uuid.NewString(), nil))

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("code = %d, want 401", w.Code)
	}
}
