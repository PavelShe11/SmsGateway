package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

const Version = "1.0.0"

type Config struct {
	App       AppConfig
	DB        DBConfig
	SMTP      SMTPConfig
	HTTP      HTTPConfig
	RateLimit RateLimitConfig
	Webhook   WebhookConfig
	Dispatch  DispatchConfig

	Observability ObservabilityConfig
}

type AppConfig struct {
	LogLevel   string
	Debug      bool
	Version    string
	InstanceID string
}

type DBConfig struct {
	Host     string
	Port     string
	Name     string
	User     string
	Password string
}

type SMTPConfig struct {
	Host     string
	Port     string
	Username string
	Password string
	From     string
}

type HTTPConfig struct {
	Port           string
	ApiURL         string
	PanelURL       string
	AllowedOrigins []string
	// TrustedProxies — сети (CIDR) или адреса прокси, чьему X-Forwarded-For верит gin при
	// определении IP клиента. От остальных заголовок игнорируется: иначе IP-лимит обходится
	// подделкой заголовка.
	TrustedProxies []string
}

// RateLimitConfig — пороги token-bucket лимитеров. IPRPS/IPBurst — общий лимит по IP
// клиента, AuthRPS/AuthBurst — строгий лимит по IP на неаутентифицированные маршруты,
// UserRPS/UserBurst — лимит авторизованного клиента (своя корзина у устройства, сессии и API-ключа).
type RateLimitConfig struct {
	IPRPS     float64
	IPBurst   int
	AuthRPS   float64
	AuthBurst int
	UserRPS   float64
	UserBurst int
}

// WebhookConfig — параметры детерминированного вывода токенов/секретов вебхуков.
type WebhookConfig struct {
	// SigningKey — корень вывода токенов и секретов. Меняется только вместе с
	// инвалидацией всех подписей: после смены ключа у каждого вебхука меняется
	// и секрет, и приёмники начнут отбрасывать доставки как неподписанные.
	SigningKey           []byte
	AllowPrivateNetworks bool
	PollInterval         time.Duration
	BatchSize            int32
	WorkerCount          int
}

type DispatchConfig struct {
	WorkerCount   int
	PollInterval  time.Duration
	LeaseDuration time.Duration
}

func Load() *Config {
	return &Config{
		App: loadAppConfig(),
		DB: DBConfig{
			Host:     requireEnv("DB_HOST"),
			Port:     requireEnv("DB_PORT"),
			Name:     requireEnv("DB_NAME"),
			User:     requireEnv("DB_USER"),
			Password: requireEnv("DB_PASSWORD"),
		},
		SMTP: SMTPConfig{
			Host:     requireEnv("SMTP_HOST"),
			Port:     getEnv("SMTP_PORT", "587"),
			Username: requireEnv("SMTP_USER"),
			Password: requireEnv("SMTP_PASS"),
			From:     requireEnv("SMTP_FROM"),
		},
		HTTP:      loadHTTPConfig(),
		RateLimit: loadRateLimitConfig(),
		Webhook:   loadWebhookConfig(),
		Dispatch:  loadDispatchConfig(),

		Observability: loadObservabilityConfig(),
	}
}

func loadDispatchConfig() DispatchConfig {
	workers := getEnvInt("DISPATCH_WORKER_COUNT", 4)
	if workers < 1 {
		workers = 4
	}
	interval, err := time.ParseDuration(getEnv("DISPATCH_POLL_INTERVAL", "1s"))
	if err != nil || interval <= 0 {
		interval = time.Second
	}
	lease, err := time.ParseDuration(getEnv("DISPATCH_LEASE_DURATION", "1m"))
	if err != nil || lease <= 0 {
		lease = time.Minute
	}
	return DispatchConfig{WorkerCount: workers, PollInterval: interval, LeaseDuration: lease}
}

func loadHTTPConfig() HTTPConfig {
	apiURL := requireEnv("API_URL")
	panelURL := getEnv("PANEL_URL", "")
	return HTTPConfig{
		Port:           getEnv("SERVER_PORT", "8080"),
		ApiURL:         apiURL,
		PanelURL:       panelURL,
		AllowedOrigins: buildAllowedOrigins(panelURL, getEnv("ALLOWED_ORIGINS", "")),
		TrustedProxies: splitList(getEnv("TRUSTED_PROXIES", defaultTrustedProxies)),
	}
}

// defaultTrustedProxies — частные сети и loopback: backend наружу не открыт, Traefik стоит
// перед ним во внутренней сети Docker. Если между клиентом и backend появится прокси с
// публичным адресом — добавить его в TRUSTED_PROXIES.
const defaultTrustedProxies = "10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,127.0.0.0/8,::1/128"

// splitList разбирает список через запятую: пробелы по краям и пустые элементы отбрасываются.
func splitList(raw string) []string {
	var out []string
	for _, p := range strings.Split(raw, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// buildAllowedOrigins формирует список доверенных Origin для CORS. Для PANEL_URL добавляются оба
// варианта схемы (http и https) — какая схема реально дойдёт до приложения, решает proxy/ingress
// перед ним, а не сам сервис, поэтому приложение не должно угадывать одну конкретную схему.
// Источники из ALLOWED_ORIGINS (через запятую) добавляются как есть, без авто-расширения схемы.
// Дубликаты и пустые значения отбрасываются.
func buildAllowedOrigins(panelURL, extra string) []string {
	seen := make(map[string]struct{})
	var out []string
	add := func(raw string) {
		o := normalizeOrigin(raw)
		if o == "" {
			return
		}
		if _, dup := seen[o]; dup {
			return
		}
		seen[o] = struct{}{}
		out = append(out, o)
	}
	if host := originHost(panelURL); host != "" {
		add("http://" + host)
		add("https://" + host)
	}
	for _, p := range strings.Split(extra, ",") {
		add(p)
	}
	return out
}

// originHost извлекает host[:port] из URL панели независимо от указанной в нём схемы.
func originHost(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Host
}

// normalizeOrigin приводит URL к каноничной форме Origin (scheme://host[:port], без пути и слэша) —
// именно так браузер присылает заголовок Origin.
func normalizeOrigin(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

func loadAppConfig() AppConfig {
	debug := os.Getenv("DEBUG") == "true"
	logLevel := os.Getenv("LOG_LEVEL")

	if debug {
		logLevel = "debug"
	} else if logLevel == "" {
		logLevel = "info"
	}

	hostname, err := os.Hostname()
	if err != nil || hostname == "" {
		hostname = "unknown"
	}
	// Суффикс на каждый запуск: реестр сокетов живёт в памяти процесса, поэтому
	// перезапущенный процесс — другой инстанс, даже в том же контейнере с тем же
	// hostname. С общим id pg_cron считал бы прежний процесс живым и не снимал бы
	// онлайн с устройств, чьи сокеты умерли вместе с ним.
	instanceID := hostname + "-" + uuid.NewString()[:8]

	return AppConfig{
		LogLevel:   logLevel,
		Debug:      debug,
		Version:    Version,
		InstanceID: instanceID,
	}
}

func requireEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		panic(fmt.Sprintf("required env variable %s is not set", key))
	}
	return v
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// loadRateLimitConfig читает пороги из env, при отсутствии — дефолты. IP-лимит — грубая
// защита от флуда: за одним IP (CGNAT оператора, офисный NAT) сидят клиенты разных
// аккаунтов, поэтому порог в разы выше лимита одного клиента.
func loadRateLimitConfig() RateLimitConfig {
	return RateLimitConfig{
		IPRPS:     getEnvFloat("RATE_LIMIT_IP_RPS", 200),
		IPBurst:   getEnvInt("RATE_LIMIT_IP_BURST", 400),
		AuthRPS:   getEnvFloat("RATE_LIMIT_AUTH_RPS", 1),
		AuthBurst: getEnvInt("RATE_LIMIT_AUTH_BURST", 5),
		UserRPS:   getEnvFloat("RATE_LIMIT_USER_RPS", 20),
		UserBurst: getEnvInt("RATE_LIMIT_USER_BURST", 40),
	}
}

// WEBHOOK_SIGNING_KEY обязателен и дефолта не имеет намеренно: значение по
// умолчанию у корня подписи означало бы, что подпись подделывает любой, кто
// читал исходники.
func loadWebhookConfig() WebhookConfig {
	batchSize, err := strconv.ParseInt(getEnv("WEBHOOK_BATCH_SIZE", "20"), 10, 32)
	if err != nil || batchSize < 1 {
		batchSize = 20
	}
	workerCount := getEnvInt("WEBHOOK_WORKER_COUNT", 4)
	if workerCount < 1 {
		workerCount = 4
	}
	pollInterval, err := time.ParseDuration(getEnv("WEBHOOK_POLL_INTERVAL", "1s"))
	if err != nil || pollInterval <= 0 {
		pollInterval = time.Second
	}
	return WebhookConfig{
		SigningKey:           []byte(requireEnv("WEBHOOK_SIGNING_KEY")),
		AllowPrivateNetworks: os.Getenv("WEBHOOK_ALLOW_PRIVATE_NETWORKS") == "true",
		PollInterval:         pollInterval,
		BatchSize:            int32(batchSize),
		WorkerCount:          workerCount,
	}
}

// ObservabilityConfig — включатели телеметрии. Пустое значение выключает свой сигнал:
// стенд без стека наблюдаемости не платит ни за /metrics, ни за трейсы.
type ObservabilityConfig struct {
	// LogFormat — console (цветной вывод, по умолчанию) или json (строка JSON на запись, для Loki).
	LogFormat string
	// MetricsPort — порт /metrics; пусто — эндпоинт не поднимается.
	MetricsPort string
	// TracesEndpoint — только включатель трассировки: адрес, выборку и имя сервиса
	// SDK OpenTelemetry сам читает из стандартных переменных OTEL_*.
	TracesEndpoint string
}

func loadObservabilityConfig() ObservabilityConfig {
	return ObservabilityConfig{
		LogFormat:      getEnv("LOG_FORMAT", "console"),
		MetricsPort:    os.Getenv("METRICS_PORT"),
		TracesEndpoint: os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"),
	}
}

func getEnvFloat(key string, fallback float64) float64 {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return fallback
	}
	return f
}

func getEnvInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}
