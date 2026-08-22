package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// capturingDeviceService — тот же fakeDeviceServiceInterface, но запоминает, дошёл ли
// вызов EditDevice до сервиса: это и есть признак "отвергнуто до сервиса" в тестах границ.
type capturingDeviceService struct {
	fakeDeviceServiceInterface
	gotCapacity *int32
	called      bool
}

func (s *capturingDeviceService) EditDevice(_ context.Context, _, _ uuid.UUID, _ *bool, _ *string, _ *string, queueCapacity *int32) error {
	s.called = true
	s.gotCapacity = queueCapacity
	return nil
}

func patchCapacity(t *testing.T, body string) (*httptest.ResponseRecorder, *capturingDeviceService) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	svc := &capturingDeviceService{
		fakeDeviceServiceInterface: fakeDeviceServiceInterface{device: &entity.Device{IsActive: true}},
	}
	h := NewDevicesHandler(svc, &fakeDeviceSender{}, &fakeSmsDispatcher{}, "", zap.NewNop())

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPatch, "/devices/x", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("device_id", uuid.New())
	c.Set("user_id", uuid.New())

	h.EditDevice(c)
	c.Writer.WriteHeaderNow()
	return rec, svc
}

// erroringDeviceService — граница ёмкости проверяется в сервисе (см. service/device_test.go),
// здесь важна только другая половина: хендлер должен развернуть apperr.ErrInvalidQueueCapacity
// в 400 с текстом ошибки, а не в 500.
type erroringDeviceService struct {
	fakeDeviceServiceInterface
}

func (erroringDeviceService) EditDevice(_ context.Context, _, _ uuid.UUID, _ *bool, _ *string, _ *string, queueCapacity *int32) error {
	if queueCapacity != nil && (*queueCapacity < 1 || *queueCapacity > 200) {
		return apperr.ErrInvalidQueueCapacity
	}
	return nil
}

func TestEditDevice_QueueCapacityOutOfRange(t *testing.T) {
	for _, body := range []string{`{"queue_capacity":0}`, `{"queue_capacity":-1}`, `{"queue_capacity":201}`} {
		gin.SetMode(gin.TestMode)
		svc := erroringDeviceService{fakeDeviceServiceInterface{device: &entity.Device{IsActive: true}}}
		h := NewDevicesHandler(svc, &fakeDeviceSender{}, &fakeSmsDispatcher{}, "", zap.NewNop())

		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPatch, "/devices/x", strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("device_id", uuid.New())
		c.Set("user_id", uuid.New())

		h.EditDevice(c)
		c.Writer.WriteHeaderNow()

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: expected 400, got %d, body=%s", body, rec.Code, rec.Body.String())
		}
	}
}

func TestEditDevice_QueueCapacityBoundsAccepted(t *testing.T) {
	for _, body := range []string{`{"queue_capacity":1}`, `{"queue_capacity":200}`} {
		rec, svc := patchCapacity(t, body)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("%s: expected 204, got %d", body, rec.Code)
		}
		if !svc.called || svc.gotCapacity == nil {
			t.Fatalf("%s: capacity must reach the service", body)
		}
	}
}

// Поле не прислали — не менять: nil должен доехать до сервиса как nil, иначе PATCH
// с одним is_active молча сбрасывал бы ёмкость.
func TestEditDevice_QueueCapacityOmitted(t *testing.T) {
	_, svc := patchCapacity(t, `{"is_active":true}`)
	if svc.gotCapacity != nil {
		t.Fatalf("omitted queue_capacity must arrive as nil, got %d", *svc.gotCapacity)
	}
}

// patchWith — тот же PATCH, но интересует пробуждение диспатча, а не код ответа.
// Пуши device_state/config уехали в DeviceService.EditDevice (см. service/device_test.go).
func patchWith(t *testing.T, body string) *fakeSmsDispatcher {
	t.Helper()
	gin.SetMode(gin.TestMode)
	dispatcher := &fakeSmsDispatcher{}
	h := NewDevicesHandler(&capturingDeviceService{}, &fakeDeviceSender{}, dispatcher, "", zap.NewNop())

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPatch, "/devices/x", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("device_id", uuid.New())
	c.Set("user_id", uuid.New())

	h.EditDevice(c)
	return dispatcher
}

// Повышение ёмкости освобождает места, но ACK-цепочка в этот момент стоит: она движется
// только на отчётах устройства, а забитый телефон отчитается лишь отправив текущее.
func TestEditDevice_CapacityWakesDispatch(t *testing.T) {
	dispatcher := patchWith(t, `{"queue_capacity":50}`)
	if len(dispatcher.dispatchedFor) != 1 {
		t.Fatalf("expected dispatch to be woken once, got %d", len(dispatcher.dispatchedFor))
	}
}
