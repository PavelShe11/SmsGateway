// latbench — замер латентности записи SMS через HTTP API стенда.
//
// Запуск: BENCH_API_KEY=<ключ> BENCH_SESSION=<cookie session> go run . [циклов] [результат.json]
//
// Что делает:
//  1. По сессии привязывает к аккаунту временное устройство latency-bench.
//  2. Фаза А (устройство офлайн): по очереди безадресная и адресная отправка,
//     каждая — POST /sms/send → PATCH canceled → DELETE.
//  3. Фаза Б: подключается по WebSocket как телефон; POST /sms/send (адресно этому
//     устройству) → ждёт задачу в сокете → PATCH processing → PATCH sent → GET → DELETE.
//  4. Удаляет все свои SMS и отвязывает устройство — только если очередь аккаунта пуста.
//
// Темп — один запрос в 350 мс: на стенде лимит 5 rps на пользователя.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"syscall"
	"time"

	"github.com/gorilla/websocket"
)

const (
	base   = "http://localhost/api"
	wsURL  = "ws://localhost/api/ws"
	warmup = 5
	gap    = 350 * time.Millisecond
	e2e    = "сквозная: старт POST → задача в сокете"
)

type auth int

const (
	noAuth auth = iota
	byKey
	bySession
	byDevice
)

type rawSample struct {
	Name string  `json:"name"`
	At   string  `json:"at"`
	Ms   float64 `json:"ms"`
}

type taskEvent struct {
	id string
	at time.Time // момент чтения из сокета
}

var (
	apiKey      = os.Getenv("BENCH_API_KEY")
	session     = os.Getenv("BENCH_SESSION")
	deviceToken string
	hc          = &http.Client{Timeout: 15 * time.Second, Transport: &http.Transport{MaxIdleConnsPerHost: 1}}
	last        time.Time // старт последнего запроса
	samples     = map[string][]float64{}
	rawLog      []rawSample // все замеры по порядку, с временем старта запроса
	throttled   int
)

func add(name string, at time.Time, ms float64) {
	samples[name] = append(samples[name], ms)
	rawLog = append(rawLog, rawSample{name, at.Format("15:04:05.000"), ms})
}

func call(method, path string, a auth, body any) (int, float64, []byte, error) {
	if w := gap - time.Since(last); w > 0 {
		time.Sleep(w)
	}
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, base+path, rd)
	if err != nil {
		return 0, 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	switch a {
	case byKey:
		req.Header.Set("X-Api-Key", apiKey)
	case bySession:
		req.Header.Set("Cookie", "session="+session)
	case byDevice:
		req.Header.Set("X-Device-Token", deviceToken)
	}
	last = time.Now()
	resp, err := hc.Do(req)
	if err != nil {
		return 0, 0, nil, err
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return resp.StatusCode, float64(time.Since(last).Microseconds()) / 1000, raw, nil
}

// step — запрос с повтором на 429. В выборку попадает только успешная попытка.
func step(name string, counted bool, method, path string, a auth, body any) (int, []byte) {
	for try := 0; try < 4; try++ {
		st, ms, raw, err := call(method, path, a, body)
		if err != nil {
			fmt.Println("ошибка запроса:", method, path, err)
			time.Sleep(time.Second)
			continue
		}
		if st == http.StatusTooManyRequests {
			throttled++
			time.Sleep(2 * time.Second)
			continue
		}
		if ok(st) && counted && name != "" {
			add(name, last, ms)
		}
		return st, raw
	}
	return 0, nil
}

func ok(st int) bool { return st >= 200 && st < 300 }

func busy() int {
	_, raw := step("", false, "GET", "/stats", byKey, nil)
	var s struct {
		Outgoing struct {
			Pending    int `json:"pending"`
			Processing int `json:"processing"`
		} `json:"outgoing"`
	}
	if json.Unmarshal(raw, &s) != nil {
		return -1
	}
	return s.Outgoing.Pending + s.Outgoing.Processing
}

type device struct {
	ID       string `json:"device_id"`
	Name     string `json:"name"`
	IsOnline bool   `json:"is_online"`
	IsActive bool   `json:"is_active"`
}

func devices() []device {
	_, raw := step("", false, "GET", "/devices", byKey, nil)
	var ds []device
	_ = json.Unmarshal(raw, &ds)
	return ds
}

func smsID(raw []byte) string {
	var r struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(raw, &r)
	return r.ID
}

func main() {
	n, out := 100, ""
	if len(os.Args) > 1 {
		n, _ = strconv.Atoi(os.Args[1])
	}
	if len(os.Args) > 2 {
		out = os.Args[2]
	}
	if apiKey == "" || session == "" {
		fmt.Println("нужны BENCH_API_KEY и BENCH_SESSION")
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	fmt.Println("старт:", time.Now().Format("2006-01-02T15:04:05"))

	if b := busy(); b != 0 {
		fmt.Println("в очереди аккаунта уже есть pending/processing SMS:", b, "— замер не начинаю")
		return
	}

	// Привязка временного устройства.
	st, raw := step("", false, "POST", "/devices/connect-link", bySession, nil)
	var link struct {
		SessionID string `json:"session_id"`
	}
	if !ok(st) || json.Unmarshal(raw, &link) != nil || link.SessionID == "" {
		fmt.Println("не удалось создать ссылку привязки:", st, string(raw))
		return
	}
	st, raw = step("", false, "POST", "/connect/"+link.SessionID, noAuth, map[string]string{
		"name": "latency-bench", "android_id": "latency-bench-" + strconv.FormatInt(time.Now().UnixNano(), 36),
	})
	var dev struct {
		DeviceID    string `json:"device_id"`
		DeviceToken string `json:"device_token"`
	}
	if !ok(st) || json.Unmarshal(raw, &dev) != nil || dev.DeviceToken == "" {
		fmt.Println("не удалось привязать устройство:", st, string(raw))
		return
	}
	deviceToken = dev.DeviceToken
	fmt.Println("временное устройство привязано:", dev.DeviceID)

	created := map[string]bool{}
	var conn *websocket.Conn
	defer func() {
		if conn != nil {
			conn.Close()
		}
		for id := range created {
			step("", false, "PATCH", "/sms/"+id, byKey, map[string]any{"status": "canceled"})
			if st, _ := step("", false, "DELETE", "/sms/"+id, byKey, nil); ok(st) || st == http.StatusNotFound {
				delete(created, id)
			}
		}
		if left := busy(); left != 0 || len(created) != 0 {
			fmt.Printf("!!! осталось pending/processing=%d, неудалённых SMS=%d — устройство %s НЕ отвязываю\n", left, len(created), dev.DeviceID)
			return
		}
		st, _ := step("", false, "POST", "/devices/"+dev.DeviceID+"/unbind", byKey, nil)
		fmt.Println("временное устройство отвязано, статус:", st)
		for _, d := range devices() {
			fmt.Printf("  осталось устройство: %s online=%v active=%v\n", d.Name, d.IsOnline, d.IsActive)
		}
		fmt.Println("конец:", time.Now().Format("2006-01-02T15:04:05"))
	}()

	othersActive := false
	for _, d := range devices() {
		if d.ID != dev.DeviceID && d.IsActive {
			othersActive = true
		}
	}

	// Фаза А: устройство офлайн, SMS остаётся pending — отмена от имени пользователя.
	fmt.Printf("фаза А: %d циклов (+%d прогрев), другие устройства активны: %v\n", n, warmup, othersActive)
	for i := 0; i < n+warmup && ctx.Err() == nil; i++ {
		counted := i >= warmup
		// Оба варианта в одном цикле, порядок чередуется — чтобы соседние запросы и
		// момент времени у них были одинаковыми.
		variants := []bool{false, true}
		if i%2 == 1 {
			variants = []bool{true, false}
		}
		for _, addressed := range variants {
			body := map[string]any{"message": "latency-bench", "correspondent_phone_number": "+70000000000"}
			name := "POST /sms/send (без адресата)"
			if addressed {
				body["requested_device_id"] = dev.DeviceID
				name = "POST /sms/send (адресная, устройство офлайн)"
			} else if othersActive { // иначе SMS уехала бы настоящему телефону
				body["requested_device_id"] = dev.DeviceID
				name = ""
			}
			st, raw := step(name, counted, "POST", "/sms/send", byKey, body)
			id := smsID(raw)
			if st != http.StatusCreated || id == "" {
				continue
			}
			created[id] = true
			step("PATCH /sms/:id canceled (пользователь)", counted, "PATCH", "/sms/"+id, byKey, map[string]any{"status": "canceled"})
			if st, _ := step("DELETE /sms/:id", counted, "DELETE", "/sms/"+id, byKey, nil); ok(st) {
				delete(created, id)
			}
		}
	}

	// Фаза Б: скрипт — телефон.
	h := http.Header{}
	h.Set("X-Device-Token", deviceToken)
	var err error
	conn, _, err = websocket.DefaultDialer.DialContext(ctx, wsURL, h)
	if err != nil {
		fmt.Println("не удалось подключить WebSocket:", err)
		return
	}
	tasks := make(chan taskEvent, 256)
	go func() {
		defer close(tasks)
		for {
			_, msg, err := conn.ReadMessage()
			if err != nil {
				return
			}
			at := time.Now()
			var ev struct {
				Event string `json:"event"`
				Data  struct {
					SmsID string `json:"sms_id"`
				} `json:"data"`
			}
			if json.Unmarshal(msg, &ev) == nil && ev.Event == "task:send_sms" {
				tasks <- taskEvent{ev.Data.SmsID, at}
			}
		}
	}()
	time.Sleep(time.Second) // сервер помечает устройство онлайн

	fmt.Printf("фаза Б: %d циклов (+%d прогрев)\n", n, warmup)
	lost := 0
loop:
	for i := 0; i < n+warmup && ctx.Err() == nil; i++ {
		counted := i >= warmup
		st, raw := step("POST /sms/send (адресная)", counted, "POST", "/sms/send", byKey, map[string]any{
			"message": "latency-bench", "correspondent_phone_number": "+70000000000", "requested_device_id": dev.DeviceID,
		})
		id := smsID(raw)
		if st != http.StatusCreated || id == "" {
			continue
		}
		created[id] = true
		posted := last // старт POST

		got := false
		deadline := time.After(10 * time.Second)
	wait:
		for {
			select {
			case t, open := <-tasks:
				if !open {
					fmt.Println("сокет закрыт сервером — фаза Б прервана")
					break loop
				}
				if t.id == id {
					if counted {
						add(e2e, posted, float64(t.at.Sub(posted).Microseconds())/1000)
					}
					got = true
					break wait
				}
			case <-deadline:
				lost++
				break wait
			}
		}
		if got {
			step("PATCH /sms/:id processing (устройство)", counted, "PATCH", "/sms/"+id, byDevice, map[string]any{"status": "processing", "sim_slot": 0})
			step("PATCH /sms/:id sent (устройство)", counted, "PATCH", "/sms/"+id, byDevice, map[string]any{"status": "sent", "sim_slot": 0})
		}
		step("GET /sms/:id", counted, "GET", "/sms/"+id, byKey, nil)
		if st, _ := step("DELETE /sms/:id", counted, "DELETE", "/sms/"+id, byKey, nil); ok(st) {
			delete(created, id)
		}
		step("GET /health", counted, "GET", "/health", noAuth, nil)
	}

	report(n, lost, out)
}

func pct(xs []float64, p float64) float64 {
	return xs[int(p/100*float64(len(xs)-1)+0.5)]
}

func report(n, lost int, out string) {
	order := []string{
		"GET /health", "GET /sms/:id",
		"POST /sms/send (без адресата)", "POST /sms/send (адресная, устройство офлайн)", "POST /sms/send (адресная)",
		"PATCH /sms/:id canceled (пользователь)",
		"PATCH /sms/:id processing (устройство)", "PATCH /sms/:id sent (устройство)",
		"DELETE /sms/:id", e2e,
	}
	type row struct {
		N                             int
		P50, P95, P99, Mean, Min, Max float64
	}
	res := map[string]row{}
	fmt.Printf("\n%-46s %4s %8s %8s %8s %8s %8s %8s  (мс)\n", "запрос", "n", "p50", "p95", "p99", "mean", "min", "max")
	for _, name := range order {
		xs := append([]float64(nil), samples[name]...)
		if len(xs) == 0 {
			continue
		}
		sort.Float64s(xs)
		sum := 0.0
		for _, x := range xs {
			sum += x
		}
		r := row{len(xs), pct(xs, 50), pct(xs, 95), pct(xs, 99), sum / float64(len(xs)), xs[0], xs[len(xs)-1]}
		res[name] = r
		pad := 46 - len([]rune(name))
		if pad < 0 {
			pad = 0
		}
		fmt.Printf("%s%*s %4d %8.2f %8.2f %8.2f %8.2f %8.2f %8.2f\n", name, pad, "", r.N, r.P50, r.P95, r.P99, r.Mean, r.Min, r.Max)
	}
	fmt.Printf("ответов 429 (повторены, в выборку не вошли): %d; задач не дождались: %d\n", throttled, lost)
	fmt.Println("\nзамеры дольше 20 мс (время старта запроса):")
	for _, r := range rawLog {
		if r.Ms > 20 {
			fmt.Printf("  %s  %7.2f мс  %s\n", r.At, r.Ms, r.Name)
		}
	}
	if out != "" {
		b, _ := json.MarshalIndent(map[string]any{
			"at": time.Now().Format("2006-01-02 15:04:05"), "cycles": n, "throttled": throttled, "lost_tasks": lost, "ms": res, "raw": rawLog,
		}, "", " ")
		_ = os.WriteFile(out, b, 0o644)
	}
}
