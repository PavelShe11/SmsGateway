// Package metrics — все метрики backend в одном месте. Префикс sms_gateway_ держит их
// одной группой в Prometheus; описание каждой — в Help, его видно в Grafana.
// Метрики Go runtime и процесса уже есть в реестре по умолчанию.
package metrics

import (
	"database/sql"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// HTTPRequestDuration — _count этой гистограммы и есть счётчик запросов, отдельный не нужен.
var HTTPRequestDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
	Name:    "sms_gateway_http_request_duration_seconds",
	Help:    "Длительность HTTP-запроса по шаблону маршрута, методу и коду ответа.",
	Buckets: []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10},
}, []string{"method", "route", "code"})

// RegisterDB — состояние пула соединений: занято, свободно, сколько раз и как долго ждали
// свободного соединения. Ожидания — самый ранний признак исчерпания пула.
func RegisterDB(db *sql.DB) {
	prometheus.MustRegister(collectors.NewDBStatsCollector(db, "main"))
}

var (
	WsEvents = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "sms_gateway_ws_events_total",
		Help: "Входящие WS-события от устройств по типу; неизвестные типы — unknown.",
	}, []string{"event"})

	DispatchPassDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "sms_gateway_dispatch_pass_duration_seconds",
		Help:    "Длительность прохода распределения; result — ok или error.",
		Buckets: []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5},
	}, []string{"result"})

	SmsSocketLatency = promauto.NewHistogram(prometheus.HistogramOpts{
		Name: "sms_gateway_sms_create_to_socket_seconds",
		Help: "От создания SMS до записи задачи в сокет телефона — серверная сквозная задержка. " +
			"Повторная выдача после переподключения тоже попадает сюда: для SMS это и есть её задержка.",
		Buckets: []float64{.05, .1, .25, .5, 1, 2.5, 5, 10, 30, 60, 300},
	})

	WebhookDeliveryDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "sms_gateway_webhook_delivery_duration_seconds",
		Help:    "Длительность попытки доставки вебхука; result — success, retry или give_up.",
		Buckets: []float64{.01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10},
	}, []string{"result"})

	ListenerReconnects = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "sms_gateway_listener_reconnects_total",
		Help: "Переподключения LISTEN-слушателя по каналу.",
	}, []string{"channel"})

	SignalsReceived = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "sms_gateway_signals_received_total",
		Help: "Полученные сигналы device_signal по виду — на каждом инстансе, включая чужие.",
	}, []string{"kind"})

	InstanceHeartbeatFailures = promauto.NewCounter(prometheus.CounterOpts{
		Name: "sms_gateway_instance_heartbeat_failures_total",
		Help: "Неудачные отметки живости инстанса: три подряд — и pg_cron снимет его устройства с online.",
	})
)

// GaugeFunc — для величин, которые компонент и так знает в каждый момент (число сокетов,
// длина очереди): значение снимается при опросе, вести счётчик вручную не нужно.
func GaugeFunc(name, help string, f func() float64) {
	promauto.NewGaugeFunc(prometheus.GaugeOpts{Name: name, Help: help}, f)
}

var WebhookEvents = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "sms_gateway_webhook_events_total",
	Help: "События в HTTP-попытках: success, retry, give_up; success не является числом уникальных событий.",
}, []string{"result"})
var WebhookBatchSize = promauto.NewHistogram(prometheus.HistogramOpts{
	Name:    "sms_gateway_webhook_batch_size",
	Help:    "Количество событий в отправленном HTTP-пакете.",
	Buckets: []float64{1, 2, 5, 10, 15, 20},
})
