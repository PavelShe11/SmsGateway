package handler

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

func TestSmsStatusTimeContract(t *testing.T) {
	const timestamp = "2026-11-02T17:20:08.123Z"
	var req updateSmsStatusesRequest
	if err := json.Unmarshal([]byte(`{"items":[{"sms_id":"id","status":"delivered","status_at":"`+timestamp+`"}]}`), &req); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(req.Items[0])
	if err != nil {
		t.Fatal(err)
	}
	var item map[string]any
	if err := json.Unmarshal(raw, &item); err != nil {
		t.Fatal(err)
	}
	if item["status_at"] != timestamp {
		t.Fatalf("event time lost: %s", raw)
	}
	instant, _ := time.Parse(time.RFC3339Nano, timestamp)
	sms := &entity.Sms{StatusAt: &instant, UpdatedAt: instant.Add(30 * time.Second)}
	got := hookMap(t, smsToResponse(sms))
	if got["status_at"] != timestamp {
		t.Fatalf("status time replaced by sync time: %v", got)
	}
	missing := hookMap(t, smsToResponse(&entity.Sms{UpdatedAt: instant}))
	if value, exists := missing["status_at"]; !exists || value != timestamp {
		t.Fatalf("missing event time must use server timestamp: %v", missing)
	}
}

func TestSmsDeviceEndpointsPassStatusAt(t *testing.T) {
	gin.SetMode(gin.TestMode)
	event := "2026-11-02T17:20:08.123Z"
	for _, path := range []string{"statuses", "receive"} {
		for _, timestamp := range []string{`"` + event + `"`, `null`} {
			svc := &fakeSmsService{}
			h := NewSmsHandler(svc, nil, zap.NewNop())
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			body := `{"items":[{"sms_id":"` + uuid.NewString() + `","status":"delivered","message":"test","correspondent_phone_number":"+71110000000","status_at":` + timestamp + `}]}`
			c.Request = httptest.NewRequest("POST", "/sms/"+path, strings.NewReader(body))
			c.Request.Header.Set("Content-Type", "application/json")
			c.Set("device_session", &entity.DeviceSession{UserID: uuid.New()})
			c.Set("device", &entity.Device{ID: uuid.New()})
			var got *time.Time
			if path == "statuses" {
				h.UpdateStatuses(c)
				if len(svc.reports) == 1 {
					got = svc.reports[0].StatusAt
				}
			} else {
				h.Receive(c)
				if len(svc.incoming) == 1 {
					got = svc.incoming[0].StatusAt
				}
			}
			if rec.Code != 200 {
				t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
			}
			if timestamp == "null" {
				if got != nil {
					t.Fatal("legacy time manufactured")
				}
			} else if got == nil || got.Format(time.RFC3339Nano) != event {
				t.Fatalf("%s event time lost: %v", path, got)
			}
		}
	}
}
