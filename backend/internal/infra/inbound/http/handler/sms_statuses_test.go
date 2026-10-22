package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// fakeSmsServiceBatch отвечает на пакетный отчёт заданной ошибкой по sms_id; batchErr — отказ
// всей пачки. calls и got показывают, что хендлер позвал сервис один раз и что передал.
type fakeSmsServiceBatch struct {
	*fakeSmsService
	errs     map[uuid.UUID]error
	batchErr error
	calls    int
	got      []service.DeviceReport
}

func (f *fakeSmsServiceBatch) UpdateDeviceTookBatch(_ context.Context, _, _ uuid.UUID, reports []service.DeviceReport) ([]error, error) {
	f.calls++
	f.got = reports
	if f.batchErr != nil {
		return nil, f.batchErr
	}
	errs := make([]error, len(reports))
	for i, r := range reports {
		errs[i] = f.errs[r.SmsID]
	}
	return errs, nil
}

func postStatuses(t *testing.T, errs map[uuid.UUID]error, ids ...string) *httptest.ResponseRecorder {
	t.Helper()
	rec, _ := postStatusesTo(t, &fakeSmsServiceBatch{fakeSmsService: &fakeSmsService{}, errs: errs}, ids...)
	return rec
}

func postStatusesTo(t *testing.T, svc *fakeSmsServiceBatch, ids ...string) (*httptest.ResponseRecorder, *fakeSmsServiceBatch) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	h := NewSmsHandler(svc, nil, zap.NewNop())

	items := make([]string, len(ids))
	for i, id := range ids {
		items[i] = fmt.Sprintf(`{"sms_id":%q,"status":"sent"}`, id)
	}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/sms/statuses", strings.NewReader(`{"items":[`+strings.Join(items, ",")+`]}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("device_session", &entity.DeviceSession{UserID: uuid.New()})
	c.Set("device", &entity.Device{ID: uuid.New()})

	h.UpdateStatuses(c)
	c.Writer.WriteHeaderNow()
	return rec, svc
}

func TestUpdateStatuses_ReportsResultPerItem(t *testing.T) {
	applied, conflict, handed, badSim, failed := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	rec, svc := postStatusesTo(t, &fakeSmsServiceBatch{fakeSmsService: &fakeSmsService{}, errs: map[uuid.UUID]error{
		conflict: apperr.ErrInvalidSmsStatus,
		handed:   apperr.ErrSmsAlreadyHanded,
		badSim:   apperr.ErrInvalidSimID,
		failed:   errors.New("boom"),
	}}, applied.String(), conflict.String(), handed.String(), badSim.String(), failed.String(), "not-a-uuid")

	if rec.Code != http.StatusOK {
		t.Fatalf("got %d: %s", rec.Code, rec.Body)
	}
	// Одна пачка — один вызов сервиса; нечитаемый sms_id до сервиса не доходит.
	if svc.calls != 1 || len(svc.got) != 5 {
		t.Fatalf("service calls = %d with %d reports, want 1 call with 5", svc.calls, len(svc.got))
	}
	var resp updateSmsStatusesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, r := range resp.Results {
		got[r.SmsID] = r.Result
	}
	for id, want := range map[string]string{
		applied.String():  "applied",
		conflict.String(): "conflict",
		handed.String():   "already_handed",
		badSim.String():   "rejected",
		failed.String():   "rejected", // сбой одного элемента не валит пакет
		"not-a-uuid":      "rejected",
	} {
		if got[id] != want {
			t.Errorf("%s: got %q, want %q", id, got[id], want)
		}
	}
}

// Недоступная БД — и отказ всей пачки сервисом, и отчёт, упавший на повторе по одному, —
// отвечает 503: остальные упадут так же.
func TestUpdateStatuses_DBUnavailableFailsWholeBatch(t *testing.T) {
	id := uuid.New()
	if rec := postStatuses(t, map[uuid.UUID]error{id: apperr.ErrDBUnavailable}, id.String()); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("per-item: got %d, want 503", rec.Code)
	}

	rec, _ := postStatusesTo(t, &fakeSmsServiceBatch{fakeSmsService: &fakeSmsService{}, batchErr: apperr.ErrDBUnavailable}, id.String())
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("batch-level: got %d, want 503", rec.Code)
	}
}
