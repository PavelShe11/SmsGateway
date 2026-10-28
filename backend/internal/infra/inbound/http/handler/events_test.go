package handler

import (
	"bufio"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common/controller"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

func readFrame(t *testing.T, r *bufio.Reader) string {
	t.Helper()
	var lines []string
	// Кадр события приходит только через coalesceWindow — запас поверх него.
	deadline := time.Now().Add(coalesceWindow + 2*time.Second)
	for time.Now().Before(deadline) {
		line, err := r.ReadString('\n')
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		line = strings.TrimRight(line, "\n")
		if line == "" {
			return strings.Join(lines, "\n")
		}
		lines = append(lines, line)
	}
	t.Fatal("timed out reading frame")
	return ""
}

func TestEventsHandler_Stream_DeliversEventAfterSubscribing(t *testing.T) {
	gin.SetMode(gin.TestMode)
	bus := controller.NewEventBus()
	h := NewEventsHandler(bus, zap.NewNop())
	userID := uuid.New()

	g := gin.New()
	g.GET("/events", func(c *gin.Context) {
		c.Set("user_id", userID)
		h.Stream(c)
	})
	srv := httptest.NewServer(g)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/events")
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	reader := bufio.NewReader(resp.Body)
	readFrame(t, reader) // ": connected" — сигнал, что подписка встала

	bus.Publish(userID, "sms", "")

	if frame := readFrame(t, reader); frame != "event: sms\ndata: {}" {
		t.Fatalf("got %q", frame)
	}
}

func TestEventsHandler_Stream_DeliversEventWithData(t *testing.T) {
	gin.SetMode(gin.TestMode)
	bus := controller.NewEventBus()
	h := NewEventsHandler(bus, zap.NewNop())
	userID := uuid.New()

	g := gin.New()
	g.GET("/events", func(c *gin.Context) {
		c.Set("user_id", userID)
		h.Stream(c)
	})
	srv := httptest.NewServer(g)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/events")
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	reader := bufio.NewReader(resp.Body)
	readFrame(t, reader) // ": connected"

	bus.Publish(userID, "bound:abc", `{"deviceId":"xyz"}`)

	want := "event: bound:abc\ndata: {\"deviceId\":\"xyz\"}"
	if frame := readFrame(t, reader); frame != want {
		t.Fatalf("got %q, want %q", frame, want)
	}
}

func TestEventsHandler_Stream_RejectsWithoutUserID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewEventsHandler(controller.NewEventBus(), zap.NewNop())

	g := gin.New()
	g.GET("/events", h.Stream)

	w := httptest.NewRecorder()
	g.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/events", nil))

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("got %d, want 401", w.Code)
	}
}

// unsubscribeSpy — EventSubscriber, который замечает конец потока: хендлер отписывается в defer.
type unsubscribeSpy struct{ done chan struct{} }

func (s *unsubscribeSpy) Subscribe(uuid.UUID) (<-chan controller.Event, func()) {
	return make(chan controller.Event), func() { close(s.done) }
}

// ReadTimeout сервера не должен рвать SSE: net/http фоном читает соединение и по истечении
// дедлайна чтения отменяет контекст запроса — хендлер обязан этот дедлайн снять.
func TestEventsHandler_Stream_OutlivesServerReadTimeout(t *testing.T) {
	gin.SetMode(gin.TestMode)
	spy := &unsubscribeSpy{done: make(chan struct{})}
	h := NewEventsHandler(spy, zap.NewNop())

	g := gin.New()
	g.GET("/events", func(c *gin.Context) {
		c.Set("user_id", uuid.New())
		h.Stream(c)
	})
	srv := httptest.NewUnstartedServer(g)
	srv.Config.ReadTimeout = 100 * time.Millisecond
	srv.Start()
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/events")
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()
	readFrame(t, bufio.NewReader(resp.Body)) // ": connected"

	select {
	case <-spy.done:
		t.Fatal("stream ended after server ReadTimeout")
	case <-time.After(500 * time.Millisecond):
	}
}
