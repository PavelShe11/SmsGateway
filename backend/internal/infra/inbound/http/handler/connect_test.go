package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type fakeConnectDeviceService struct {
	device      *entity.Device
	token       string
	staleOwners []uuid.UUID // Task 5: настраивается тестом, по умолчанию nil
}

func (f fakeConnectDeviceService) BindDeviceByID(ctx context.Context, bindingID uuid.UUID, name, androidID string) (*entity.Device, string, []uuid.UUID, error) {
	return f.device, f.token, f.staleOwners, nil
}

func TestConnectHandler_Handle_ReturnsUserID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	userID := uuid.New()
	device := &entity.Device{ID: uuid.New(), ShortID: "ABC123", UserID: &userID}
	svc := fakeConnectDeviceService{device: device, token: "plain-token"}
	h := NewConnectHandler(svc, &fakeSmsDispatcher{}, "https://api.example.com", zap.NewNop())

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/connect/"+uuid.New().String(), strings.NewReader(`{"name":"My phone","android_id":"abc"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "id", Value: uuid.New().String()}}

	h.Handle(c)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var resp connectResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}
	if resp.UserID != userID.String() {
		t.Fatalf("expected user_id=%s, got %q", userID, resp.UserID)
	}
}

func TestConnectHandler_Handle_DispatchesForStaleAnchorOwners(t *testing.T) {
	gin.SetMode(gin.TestMode)
	staleOwner := uuid.New()
	device := &entity.Device{ID: uuid.New(), ShortID: "ABC123"}
	svc := fakeConnectDeviceService{device: device, token: "plain-token", staleOwners: []uuid.UUID{staleOwner}}
	dispatcher := &fakeSmsDispatcher{}
	h := NewConnectHandler(svc, dispatcher, "https://api.example.com", zap.NewNop())

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/connect/"+uuid.New().String(), strings.NewReader(`{"name":"My phone","android_id":"abc"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "id", Value: uuid.New().String()}}

	h.Handle(c)

	if len(dispatcher.dispatchedFor) != 1 || dispatcher.dispatchedFor[0] != staleOwner {
		t.Fatalf("expected DispatchForUser called for %s, got %v", staleOwner, dispatcher.dispatchedFor)
	}
}
