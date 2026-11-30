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

type fakeWebhookService struct {
	createErr error
	updateErr error
}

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

func (f fakeWebhookService) UpdateEvents(_ context.Context, id, userID uuid.UUID, events []string) (*entity.Webhook, error) {
	return &entity.Webhook{ID: id, UserID: userID, URL: "https://api.example.com/hook", Events: events}, f.updateErr
}
func TestWebhookHandler_UpdateEvents(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name, id, body string
		anonymous      bool
		err            error
		status         int
	}{
		{name: "success", body: `{"events":["sms:received"]}`, status: 200},
		{name: "url rejected", body: `{"events":["sms:received"],"url":"https://other.test"}`, status: 400},
		{name: "status rejected", body: `{"events":["sms:received"],"is_active":false}`, status: 400},
		{name: "trailing json", body: `{"events":["sms:received"]} {}`, status: 400},
		{name: "invalid UUID", id: "invalid", body: `{"events":["sms:received"]}`, status: 400},
		{name: "anonymous", body: `{"events":["sms:received"]}`, anonymous: true, status: 401},
		{name: "not found or foreign", body: `{"events":["sms:received"]}`, err: apperr.ErrWebhookNotFound, status: 404},
		{name: "missing events", body: `{}`, err: apperr.ErrWebhookNoEvents, status: 400},
		{name: "empty events", body: `{"events":[]}`, err: apperr.ErrWebhookNoEvents, status: 400},
		{name: "unknown event", body: `{"events":["other"]}`, err: apperr.ErrWebhookUnknownEvent, status: 400},
		{name: "database unavailable", body: `{"events":["sms:received"]}`, err: apperr.ErrDBUnavailable, status: 503},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id := tc.id
			if id == "" {
				id = uuid.NewString()
			}
			h := NewWebhookHandler(fakeWebhookService{updateErr: tc.err}, zap.NewNop())
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Params = gin.Params{{Key: "id", Value: id}}
			c.Request = httptest.NewRequest(http.MethodPut, "/webhooks/"+id+"/events", strings.NewReader(tc.body))
			if !tc.anonymous {
				c.Set("user_id", uuid.New())
			}
			h.UpdateEvents(c)
			if w.Code != tc.status {
				t.Fatalf("status=%d want=%d body=%s", w.Code, tc.status, w.Body.String())
			}
			if tc.status == 200 && (!strings.Contains(w.Body.String(), id) || !strings.Contains(w.Body.String(), "sms:received")) {
				t.Fatal(w.Body.String())
			}
		})
	}
}
func TestWebhookHandler_ToggleStatusUnchanged(t *testing.T) {
	h := NewWebhookHandler(fakeWebhookService{}, zap.NewNop())
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Params = gin.Params{{Key: "id", Value: uuid.NewString()}}
	c.Request = httptest.NewRequest(http.MethodPatch, "/webhooks/id", strings.NewReader(`{"is_active":false}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("user_id", uuid.New())
	h.ToggleStatus(c)
	c.Writer.WriteHeaderNow()
	if w.Code != http.StatusNoContent {
		t.Fatalf("status=%d", w.Code)
	}
}
