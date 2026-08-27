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
	gotWeight   *int32
	called      bool
	// dispatchNeeded — то, что вернул бы настоящий DeviceService, решив, что изменение
	// освободило места (§5). Сам расчёт перехода теперь его дело, не хендлера.
	dispatchNeeded bool
}

func (s *capturingDeviceService) EditDevice(_ context.Context, _, _ uuid.UUID, _ *bool, _ *string, _ *string, queueCapacity *int32, balancerWeight *int32) (bool, error) {
	s.called = true
	s.gotCapacity = queueCapacity
	s.gotWeight = balancerWeight
	return s.dispatchNeeded, nil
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

func (erroringDeviceService) EditDevice(_ context.Context, _, _ uuid.UUID, _ *bool, _ *string, _ *string, queueCapacity *int32, balancerWeight *int32) (bool, error) {
	if queueCapacity != nil && (*queueCapacity < 1 || *queueCapacity > 200) {
		return false, apperr.ErrInvalidQueueCapacity
	}
	if balancerWeight != nil && (*balancerWeight < 1 || *balancerWeight > 100) {
		return false, apperr.ErrInvalidBalancerWeight
	}
	return false, nil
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

func TestEditDevice_BalancerWeightOutOfRange(t *testing.T) {
	for _, body := range []string{`{"balancer_weight":0}`, `{"balancer_weight":-1}`, `{"balancer_weight":101}`} {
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

func TestEditDevice_BalancerWeightBoundsAccepted(t *testing.T) {
	for _, body := range []string{`{"balancer_weight":1}`, `{"balancer_weight":100}`} {
		rec, svc := patchCapacity(t, body)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("%s: expected 204, got %d", body, rec.Code)
		}
		if !svc.called || svc.gotWeight == nil {
			t.Fatalf("%s: weight must reach the service", body)
		}
	}
}

// Поле не прислали — не менять: nil должен доехать до сервиса как nil.
func TestEditDevice_BalancerWeightOmitted(t *testing.T) {
	_, svc := patchCapacity(t, `{"is_active":true}`)
	if svc.gotWeight != nil {
		t.Fatalf("omitted balancer_weight must arrive as nil, got %d", *svc.gotWeight)
	}
}
