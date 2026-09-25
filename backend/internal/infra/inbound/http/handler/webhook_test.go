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

type fakeWebhookService struct{ createErr error }

func (f fakeWebhookService) List(context.Context, uuid.UUID) ([]*entity.Webhook, error) {
	return nil, nil
}
func (f fakeWebhookService) Credentials(uuid.UUID, string) (string, string, error) {
	return "tok", "whsec_sec", nil
}
func (f fakeWebhookService) Verify(context.Context, uuid.UUID, string) (bool, error) {
	return true, nil
}
func (f fakeWebhookService) Create(context.Context, uuid.UUID, string, []string) (*entity.Webhook, error) {
	if f.createErr != nil {
		return nil, f.createErr
	}
	return &entity.Webhook{ID: uuid.New(), URL: "https://api.example.com/hook"}, nil
}
func (f fakeWebhookService) SetActive(context.Context, uuid.UUID, uuid.UUID, bool) error { return nil }
func (f fakeWebhookService) Delete(context.Context, uuid.UUID, uuid.UUID) error          { return nil }

// Каждая доменная ошибка Create должна превращаться в свой код: модалка выбирает
// поведение именно по нему, а не по тексту.
func TestWebhookHandler_CreateMapsDomainErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cases := map[error]int{
		nil:                           http.StatusCreated,
		apperr.ErrWebhookURLTaken:     http.StatusConflict,
		apperr.ErrWebhookNotVerified:  http.StatusPreconditionFailed,
		apperr.ErrWebhookLimitReached: http.StatusUnprocessableEntity,
		apperr.ErrWebhookUnknownEvent: http.StatusBadRequest,
		apperr.ErrWebhookInvalidURL:   http.StatusBadRequest,
	}

	for svcErr, wantCode := range cases {
		h := NewWebhookHandler(fakeWebhookService{createErr: svcErr}, zap.NewNop())
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/webhooks",
			strings.NewReader(`{"url":"https://api.example.com/hook","events":["sms:created"]}`))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("user_id", uuid.New())

		h.Create(c)
		if w.Code != wantCode {
			t.Errorf("service error %v: want %d, got %d", svcErr, wantCode, w.Code)
		}
	}
}

// SessionAuth мягкий: он кладёт user_id или пропускает запрос дальше. Без явной
// проверки в хендлере неаутентифицированный запрос дошёл бы до сервиса.
func TestWebhookHandler_RequiresUserID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewWebhookHandler(fakeWebhookService{}, zap.NewNop())

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/webhooks", nil)

	h.List(c)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("want 401 without user_id, got %d", w.Code)
	}
}
