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

// fakeSmsServiceWithErr — fakeSmsService с переопределённым UpdateStatus, чтобы
// проверить маппинг доменной ошибки §14 в HTTP-ответ, не трогая остальную часть
// SmsServiceInterface (она наследуется от *fakeSmsService как есть).
type fakeSmsServiceWithErr struct {
	*fakeSmsService
	updateStatusErr error
}

func (f *fakeSmsServiceWithErr) UpdateStatus(ctx context.Context, id, userID uuid.UUID, status entity.SmsStatus, errMsg *string) error {
	return f.updateStatusErr
}

// 409, а не 400: запрос корректен, отказ вызван состоянием ресурса.
func TestPatchSms_HandedCancelReturns409(t *testing.T) {
	gin.SetMode(gin.TestMode)
	fake := &fakeSmsServiceWithErr{fakeSmsService: &fakeSmsService{}, updateStatusErr: apperr.ErrSmsAlreadyHanded}
	h := NewSmsHandler(fake, nil, zap.NewNop())

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	body := `{"status":"canceled"}`
	c.Request = httptest.NewRequest(http.MethodPatch, "/sms/"+uuid.New().String(), strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "sms_id", Value: uuid.New().String()}}
	c.Set("user_id", uuid.New())

	h.UpdateStatus(c)
	c.Writer.WriteHeaderNow()

	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", rec.Code, rec.Body)
	}
}

// Устройства шлют статусы пачкой в POST /sms/statuses: PATCH /sms/:id без user_id — 401,
// даже если в контексте сессия устройства.
func TestPatchSms_DeviceSessionIsUnauthorized(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSmsHandler(&fakeSmsService{}, nil, zap.NewNop())

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	smsID := uuid.New().String()
	c.Request = httptest.NewRequest(http.MethodPatch, "/sms/"+smsID, strings.NewReader(`{"status":"sent"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "sms_id", Value: smsID}}
	c.Set("device_session", &entity.DeviceSession{UserID: uuid.New()})
	c.Set("device", &entity.Device{ID: uuid.New()})

	h.UpdateStatus(c)
	c.Writer.WriteHeaderNow()

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d: %s", rec.Code, rec.Body)
	}
}
