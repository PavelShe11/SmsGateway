package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// fakeSmsService — минимальный SmsServiceInterface, запоминающий последний вызов Send:
// признак того, дошло ли поле до сервиса, не зависит от вида ответа.
type fakeSmsService struct {
	lastSend struct {
		RequestedDeviceID *uuid.UUID
		RequestedSimID    *uuid.UUID
	}
	countParams service.ListSmsParams
	reports     []service.DeviceReport
	incoming    []service.IncomingItem
}

func (f *fakeSmsService) Send(ctx context.Context, userID uuid.UUID, message, correspondentPhoneNumber string, requestedDeviceID *uuid.UUID, requestedSimID *uuid.UUID, fromPhoneNumber *string) (uuid.UUID, error) {
	f.lastSend.RequestedDeviceID = requestedDeviceID
	f.lastSend.RequestedSimID = requestedSimID
	return uuid.New(), nil
}

func (f *fakeSmsService) GetByID(ctx context.Context, id, userID uuid.UUID) (*entity.Sms, error) {
	return nil, nil
}

func (f *fakeSmsService) UpdateStatus(ctx context.Context, id, userID uuid.UUID, status entity.SmsStatus, errMsg *string) error {
	return nil
}

func (f *fakeSmsService) UpdateDeviceTookBatch(ctx context.Context, userID, deviceID uuid.UUID, reports []service.DeviceReport) ([]error, error) {
	f.reports = reports
	return make([]error, len(reports)), nil
}

func (f *fakeSmsService) CreateIncoming(ctx context.Context, userID, deviceID uuid.UUID, simID *uuid.UUID, phone, message string) (*entity.Sms, error) {
	return nil, nil
}

func (f *fakeSmsService) CreateIncomingBatch(ctx context.Context, userID, deviceID uuid.UUID, items []service.IncomingItem) error {
	f.incoming = items
	return nil
}

func (f *fakeSmsService) Delete(ctx context.Context, id, userID uuid.UUID) error {
	return nil
}

func (f *fakeSmsService) List(ctx context.Context, params service.ListSmsParams) ([]*entity.Sms, error) {
	return nil, nil
}

func (f *fakeSmsService) CountByStatus(ctx context.Context, params service.ListSmsParams) (map[string]int64, error) {
	f.countParams = params
	return nil, nil
}

var deviceID = uuid.New()
var svc = &fakeSmsService{}

// doRequest прогоняет тело запроса через настоящий SmsHandler.Send, минуя роутер:
// авторизация (user_id) выставляется так же, как её выставляет middleware в проде.
func doRequest(t *testing.T, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	svc.lastSend = struct {
		RequestedDeviceID *uuid.UUID
		RequestedSimID    *uuid.UUID
	}{}
	h := NewSmsHandler(svc, nil, zap.NewNop())

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(method, path, strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("user_id", uuid.New())

	h.Send(c)
	c.Writer.WriteHeaderNow()
	return rec
}

// Контракт сломан намеренно и без алиасов: старое имя должно перестать приниматься,
// иначе клиент продолжит слать device_id и молча получит SMS без адресации.
func TestSendSms_UsesRequestedDeviceID(t *testing.T) {
	body := `{"message":"m","correspondent_phone_number":"+70000000000",` +
		`"requested_device_id":"` + deviceID.String() + `"}`

	rec := doRequest(t, http.MethodPost, "/sms/send", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("requested_device_id должен приниматься, got %d: %s", rec.Code, rec.Body)
	}
	if got := svc.lastSend.RequestedDeviceID; got == nil || *got != deviceID {
		t.Fatalf("requested_device_id должен доехать до сервиса, got %v", got)
	}
}

func TestSendSms_OldDeviceIDIgnored(t *testing.T) {
	body := `{"message":"m","correspondent_phone_number":"+70000000000",` +
		`"device_id":"` + deviceID.String() + `"}`

	rec := doRequest(t, http.MethodPost, "/sms/send", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("запрос корректен, got %d", rec.Code)
	}
	if svc.lastSend.RequestedDeviceID != nil {
		t.Fatal("старое имя device_id не должно распознаваться — переходного периода нет")
	}
}

func TestCounters_PassesFilters(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSmsHandler(svc, nil, zap.NewNop())

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/sms/counters?search=111&direction=outgoing", nil)
	c.Set("user_id", uuid.New())

	h.Counters(c)
	c.Writer.WriteHeaderNow()

	if rec.Code != http.StatusOK {
		t.Fatalf("got %d: %s", rec.Code, rec.Body)
	}
	if svc.countParams.Search != "111" || svc.countParams.FilterDirection != "outgoing" {
		t.Fatalf("фильтры должны доехать до счётчиков, got %+v", svc.countParams)
	}
}

func TestSmsCountersFromMap_Received(t *testing.T) {
	got := smsCountersFromMap(map[string]int64{"received": 7, "sent": 5})
	if got.Received != 7 || got.Sent != 5 || got.Total != 12 {
		t.Fatalf("unexpected counters: %+v", got)
	}
}
