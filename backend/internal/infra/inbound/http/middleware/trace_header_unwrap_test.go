package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

// За TraceHeader дедлайны соединения должны сниматься: так /events переживает WriteTimeout.
func TestTraceHeader_ResponseControllerReachesConnection(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var werr, rerr error
	r := gin.New()
	r.Use(TraceHeader())
	r.GET("/", func(c *gin.Context) {
		rc := http.NewResponseController(c.Writer)
		werr = rc.SetWriteDeadline(time.Time{})
		rerr = rc.SetReadDeadline(time.Time{})
	})
	srv := httptest.NewServer(r)
	defer srv.Close()

	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if werr != nil || rerr != nil {
		t.Fatalf("deadlines not reachable: write=%v read=%v", werr, rerr)
	}
}
