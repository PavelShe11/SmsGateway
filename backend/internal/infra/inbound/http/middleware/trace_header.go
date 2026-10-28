package middleware

import (
	"bytes"
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// errBodyLimit — сколько байт тела ответа с ошибкой запоминаем: {"error":"..."} короткий.
const errBodyLimit = 512

// errCapture запоминает тело ответов со статусом ≥ 400, чтобы строка доступа и спан несли причину
// отказа, а не один статус. Успешные ответы не копируются.
type errCapture struct {
	gin.ResponseWriter
	buf bytes.Buffer
}

// Unwrap нужен http.ResponseController: без него SetWriteDeadline/SetReadDeadline на запросе
// за этим middleware возвращают ErrNotSupported, и SSE-поток режет WriteTimeout сервера.
func (w *errCapture) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *errCapture) Write(b []byte) (int, error) {
	if w.Status() >= 400 && w.buf.Len() < errBodyLimit {
		w.buf.Write(b)
	}
	return w.ResponseWriter.Write(b)
}

// TraceHeader отдаёт клиенту trace_id запроса в X-Trace-Id (его видно в консоли браузера — по нему
// поддержка находит запрос в логах и Tempo) и после хендлера помечает спан запроса тем, кто пришёл
// и чем кончилось: user_id, auth, device_id, sms_id, error. Заголовок ставится до хендлера, поэтому
// есть и в ответах с ошибкой.
func TraceHeader() gin.HandlerFunc {
	return func(c *gin.Context) {
		span := trace.SpanFromContext(c.Request.Context())
		if sc := span.SpanContext(); sc.IsValid() {
			c.Header("X-Trace-Id", sc.TraceID().String())
		}
		w := &errCapture{ResponseWriter: c.Writer}
		c.Writer = w
		c.Next()
		for _, kv := range requestInfo(c) {
			span.SetAttributes(attribute.String(kv[0], kv[1]))
		}
	}
}

// requestInfo — кто и что запрашивал, плюс причина отказа при статусе ≥ 400. Источник и для строки
// доступа, и для атрибутов спана. Пустые значения пропускаются.
func requestInfo(c *gin.Context) [][2]string {
	var out [][2]string
	add := func(k string, v any) {
		if v != nil && v != "" {
			out = append(out, [2]string{k, toString(v)})
		}
	}
	if v, ok := c.Get("user_id"); ok {
		add("user_id", v)
		switch {
		case c.Keys["session_id"] != nil:
			add("auth", "session")
		case c.Keys["device_session"] != nil:
			add("auth", "device")
		default:
			add("auth", "apikey")
		}
	}
	if v, ok := c.Get("device_id"); ok {
		add("device_id", v)
	}
	if v, ok := c.Get("sms_id"); ok {
		add("sms_id", v)
	}
	if w, ok := c.Writer.(*errCapture); ok && w.buf.Len() > 0 {
		var body struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(w.buf.Bytes(), &body) == nil {
			add("error", body.Error)
		}
	}
	return out
}

func toString(v any) string {
	if s, ok := v.(interface{ String() string }); ok {
		return s.String()
	}
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}
