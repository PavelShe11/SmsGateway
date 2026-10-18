package common

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/gin-gonic/gin"
)

func TestRespondUnexpectedError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for name, tc := range map[string]struct {
		err      error
		wantCode int
		wantBody string
	}{
		"db unavailable": {fmt.Errorf("%w: failed to connect", apperr.ErrDBUnavailable), http.StatusServiceUnavailable, `{"error":"service unavailable"}`},
		"other":          {errors.New("boom"), http.StatusInternalServerError, `{"error":"internal server error"}`},
	} {
		t.Run(name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			RespondUnexpectedError(c, tc.err)
			if w.Code != tc.wantCode || w.Body.String() != tc.wantBody {
				t.Fatalf("got %d %s, want %d %s", w.Code, w.Body.String(), tc.wantCode, tc.wantBody)
			}
		})
	}
}
