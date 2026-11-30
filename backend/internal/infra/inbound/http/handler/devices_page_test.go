package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// Без page_size — прежний массив (публичный API), с page_size — объект страницы, кривые параметры — 400.
func TestGetAllDevices_PageParams(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewDevicesHandler(fakeDeviceServiceInterface{}, &spyPublisher{}, &fakeSmsDispatcher{}, "", zap.NewNop())

	cases := []struct {
		name, query string
		code        int
		prefix      string
	}{
		{"без параметров — массив", "", http.StatusOK, "["},
		{"page_size — объект", "?page_size=15", http.StatusOK, "{"},
		{"все параметры", "?page=2&page_size=15&status=online&search=pix", http.StatusOK, "{"},
		{"page_size 0", "?page_size=0", http.StatusBadRequest, ""},
		{"page_size больше 100", "?page_size=101", http.StatusBadRequest, ""},
		{"page 0", "?page=0&page_size=15", http.StatusBadRequest, ""},
		{"неизвестная вкладка", "?page_size=15&status=broken", http.StatusBadRequest, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodGet, "/devices"+tc.query, nil)
			c.Set("user_id", uuid.New())

			h.GetAllDevices(c)

			if rec.Code != tc.code {
				t.Fatalf("code = %d, want %d: %s", rec.Code, tc.code, rec.Body)
			}
			if tc.prefix != "" && !strings.HasPrefix(rec.Body.String(), tc.prefix) {
				t.Fatalf("body = %s, want prefix %q", rec.Body, tc.prefix)
			}
		})
	}
}
