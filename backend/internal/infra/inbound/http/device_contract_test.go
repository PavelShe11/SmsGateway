package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/inbound/http/middleware"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type contractDeviceLookup struct{ err error }

func (lookup contractDeviceLookup) FindByToken(context.Context, string) (*entity.Device, *entity.DeviceSession, error) {
	return nil, nil, lookup.err
}

func TestAgentStatusAuthorizationContract(t *testing.T) {
	pass := func(c *gin.Context) { c.Next() }
	for _, tc := range []struct {
		name   string
		err    error
		status int
	}{
		{"unknown token", apperr.ErrNotFound, 401},
		{"storage unavailable", apperr.ErrDBUnavailable, 503},
	} {
		t.Run(tc.name, func(t *testing.T) {
			auth := middleware.DeviceTokenAuth(contractDeviceLookup{tc.err}, zap.NewNop())
			router := NewRouter(nil, nil, pass, pass, pass, pass, pass, pass, auth, pass, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
			req := httptest.NewRequest("POST", "/sms/statuses", strings.NewReader(`{"items":[]}`))
			req.Header.Set("X-Device-Token", "contract-device")
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			router.Handler().ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.status, rec.Body)
			}
		})
	}
}

// TestConsumerPact replays exact HTTP requests with status-only expectations.
// Reject unsupported fields so a new matcher or body assertion cannot be silently lost.
func TestConsumerPact(t *testing.T) {
	path := os.Getenv("CONTRACT_PACT_FILE")
	if path == "" {
		t.Skip("set CONTRACT_PACT_FILE to the generated consumer Pact")
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	var pact struct {
		Consumer, Provider struct{ Name string }
		Metadata           json.RawMessage
		Interactions       []struct {
			Description    string
			ProviderStates []struct{ Name string }
			Request        struct {
				Method, Path string
				Headers      map[string]string
				Body         json.RawMessage
			}
			Response struct{ Status int }
		}
	}
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&pact); err != nil {
		t.Fatal(err)
	}
	if pact.Provider.Name != "SMS Gateway" || len(pact.Interactions) == 0 {
		t.Fatal("invalid provider or empty pact")
	}
	for _, interaction := range pact.Interactions {
		t.Run(interaction.Description, func(t *testing.T) {
			if len(interaction.ProviderStates) != 1 {
				t.Fatal("expected one provider state")
			}
			states := map[string]error{"unknown device token": apperr.ErrNotFound, "device lookup unavailable": apperr.ErrDBUnavailable}
			lookupErr, ok := states[interaction.ProviderStates[0].Name]
			if !ok {
				t.Fatalf("unknown provider state %q", interaction.ProviderStates[0].Name)
			}
			pass := func(c *gin.Context) { c.Next() }
			auth := middleware.DeviceTokenAuth(contractDeviceLookup{lookupErr}, zap.NewNop())
			router := NewRouter(nil, nil, pass, pass, pass, pass, pass, pass, auth, pass, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
			srv := httptest.NewServer(router.Handler())
			defer srv.Close()
			req, err := http.NewRequest(interaction.Request.Method, srv.URL+interaction.Request.Path, bytes.NewReader(interaction.Request.Body))
			if err != nil {
				t.Fatal(err)
			}
			for k, v := range interaction.Request.Headers {
				req.Header.Set(k, v)
			}
			resp, err := srv.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != interaction.Response.Status {
				t.Fatalf("status %d, expected %d", resp.StatusCode, interaction.Response.Status)
			}
		})
	}
}
