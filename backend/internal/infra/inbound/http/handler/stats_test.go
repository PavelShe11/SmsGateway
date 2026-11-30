package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type fakeStatsService struct{ limit int32 }

func (f *fakeStatsService) OutgoingCounters(context.Context, uuid.UUID, string) (service.OutgoingCounters, error) {
	return service.OutgoingCounters{}, nil
}

func (f *fakeStatsService) IncomingCount(context.Context, uuid.UUID, string) (int64, error) {
	return 0, nil
}

func (f *fakeStatsService) Devices(_ context.Context, _ uuid.UUID, limit int32) (service.DeviceStats, []*entity.Device, error) {
	f.limit = limit
	return service.DeviceStats{}, nil, nil
}

// page_size: по умолчанию 10, 0 — только сводка, вне 0–100 и не число — 400 без вызова сервиса.
func TestStatsDevices_PageSize(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		name, query string
		code        int
		limit       int32
	}{
		{"по умолчанию", "", http.StatusOK, 10},
		{"только сводка", "?page_size=0", http.StatusOK, 0},
		{"сколько влезает", "?page_size=6", http.StatusOK, 6},
		{"отрицательный", "?page_size=-1", http.StatusBadRequest, -1},
		{"больше 100", "?page_size=101", http.StatusBadRequest, -1},
		{"не число", "?page_size=x", http.StatusBadRequest, -1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeStatsService{limit: -1}
			h := NewStatsHandler(fake, zap.NewNop())
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodGet, "/dashboard/devices"+tc.query, nil)
			c.Set("user_id", uuid.New())

			h.Devices(c)

			if rec.Code != tc.code || fake.limit != tc.limit {
				t.Fatalf("code=%d limit=%d, want code=%d limit=%d", rec.Code, fake.limit, tc.code, tc.limit)
			}
		})
	}
}
