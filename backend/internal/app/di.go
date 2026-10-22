package app

import (
	"context"
	"errors"
	nethttp "net/http"
	"syscall"

	"github.com/PavelShe11/SmsGateway/backend/internal/config"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common/closer"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common/controller"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common/metrics"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common/telemetry"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/inbound/dispatch"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/inbound/http"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/inbound/http/handler"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/inbound/http/middleware"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/inbound/signal"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/inbound/userevent"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/inbound/ws"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/repo"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/sender"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/webhook"
	"github.com/PavelShe11/SmsGateway/backend/internal/service"
	"github.com/PavelShe11/SmsGateway/backend/utils/logger"
	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	"go.uber.org/zap"
)

type diContainer struct {
	cfg       *config.Config
	log       *zap.Logger
	db        *sqlx.DB
	txManager *postgres.TxManager

	metricsStarted bool
	tracingStarted bool

	userRepo            *repo.UserRepo
	otpRepo             *repo.OtpRepo
	sessionRepo         *repo.SessionRepo
	smsRepo             *repo.SmsRepo
	simRepo             *repo.SimRepo
	apiKeyRepo          *repo.ApiKeyRepo
	deviceRepo          *repo.DeviceRepo
	bindingSessionRepo  *repo.BindingSessionRepo
	deviceSessionRepo   *repo.DeviceSessionRepo
	dispatchRepo        *repo.DispatchRepo
	dispatchTaskRepo    *repo.DispatchTaskRepo
	instanceRepo        *repo.InstanceRepo
	webhookRepo         *repo.WebhookRepo
	webhookDeliveryRepo *repo.WebhookDeliveryRepo

	instanceHeartbeat *postgres.InstanceHeartbeat
	webhookWorker     *webhook.Worker
	dispatchWorker    *dispatch.Worker
	deliveryQueue     *dispatch.DeliveryQueue

	signalPublisher *postgres.SignalPublisher
	signalListener  *signal.Listener

	userEventPublisher *postgres.UserEventPublisher
	eventBus           *controller.EventBus
	userEventListener  *signal.Listener

	webhookEnqueuer *postgres.WebhookEnqueuer

	authService     *service.AuthService
	smsService      *service.SmsService
	dispatchService *service.DispatchService
	deliveryService *service.DeliveryService
	apiKeyService   *service.ApiKeyService
	deviceService   *service.DeviceService
	statsService    *service.StatsService
	userService     *service.UserService
	webhookService  *service.WebhookService

	webhookClient *nethttp.Client

	wsController *controller.Ws
	wsSender     *sender.Ws
	wsRouter     *ws.Router
	wsHandler    *handler.WsHandler

	router *http.Router

	authHandler    *handler.AuthHandler
	smsHandler     *handler.SmsHandler
	apiKeyHandler  *handler.ApiKeyHandler
	webhookHandler *handler.WebhookHandler
	deviceHandler  *handler.DevicesHandler
	statsHandler   *handler.StatsHandler
	connectHandler *handler.ConnectHandler
	userHandler    *handler.UserHandler
	eventsHandler  *handler.EventsHandler

	emailSender *sender.Email
}

// ── Корни: конфиг, логгер, БД ────────────────────────────────────────────────

func (d *diContainer) Config() *config.Config {
	if d.cfg == nil {
		d.cfg = config.Load()
	}
	return d.cfg
}

func (d *diContainer) Logger() *zap.Logger {
	if d.log == nil {
		log, err := logger.New(d.Config().App.LogLevel, d.Config().Observability.LogFormat)
		if err != nil {
			panic("init logger: " + err.Error())
		}
		zap.ReplaceGlobals(log)
		closer.Add("logger", func(_ context.Context) error {
			err := log.Sync()
			if err != nil && !errors.Is(err, syscall.EINVAL) {
				return err
			}
			return nil
		})
		d.log = log
	}
	return d.log
}

func (d *diContainer) DB() *sqlx.DB {
	if d.db == nil {
		db, err := postgres.NewDB(d.Config().DB, d.Logger())
		if err != nil {
			d.Logger().Fatal("failed to connect to db", zap.Error(err))
		}
		metrics.RegisterDB(db.DB)
		closer.Add("база данных", func(_ context.Context) error {
			return db.Close()
		})
		if err := postgres.RunMigrations(db, d.Logger()); err != nil {
			d.Logger().Fatal("failed to run migrations", zap.Error(err))
		}
		if err := postgres.InitPgCron(context.Background(), db); err != nil {
			d.Logger().Warn("pg_cron init failed", zap.Error(err))
		}
		d.db = db
	}
	return d.db
}

// ── Репозитории ──────────────────────────────────────────────────────────────

// TxDB — соединение для репозиториев: внутри tx.Do это транзакция из контекста, вне — пул.
func (d *diContainer) TxDB() postgres.TxDB {
	return postgres.NewTxDB(d.DB().DB)
}

func (d *diContainer) TxManager() *postgres.TxManager {
	if d.txManager == nil {
		d.txManager = postgres.NewTxManager(d.DB().DB)
	}
	return d.txManager
}

func (d *diContainer) UserRepo() *repo.UserRepo {
	if d.userRepo == nil {
		d.userRepo = repo.NewUserRepo(d.TxDB())
	}
	return d.userRepo
}

func (d *diContainer) OtpRepo() *repo.OtpRepo {
	if d.otpRepo == nil {
		d.otpRepo = repo.NewOtpRepo(d.TxDB())
	}
	return d.otpRepo
}

func (d *diContainer) SessionRepo() *repo.SessionRepo {
	if d.sessionRepo == nil {
		d.sessionRepo = repo.NewSessionRepo(d.TxDB())
	}
	return d.sessionRepo
}

func (d *diContainer) SmsRepo() *repo.SmsRepo {
	if d.smsRepo == nil {
		d.smsRepo = repo.NewSmsRepo(d.TxDB())
	}
	return d.smsRepo
}

func (d *diContainer) SimRepo() *repo.SimRepo {
	if d.simRepo == nil {
		d.simRepo = repo.NewSimRepo(d.TxDB())
	}
	return d.simRepo
}

func (d *diContainer) ApiKeyRepo() *repo.ApiKeyRepo {
	if d.apiKeyRepo == nil {
		d.apiKeyRepo = repo.NewApiKeyRepo(d.TxDB())
	}
	return d.apiKeyRepo
}

func (d *diContainer) DeviceRepo() *repo.DeviceRepo {
	if d.deviceRepo == nil {
		d.deviceRepo = repo.NewDeviceRepo(d.TxDB())
	}
	return d.deviceRepo
}

func (d *diContainer) BindingSessionRepo() *repo.BindingSessionRepo {
	if d.bindingSessionRepo == nil {
		d.bindingSessionRepo = repo.NewBindingSessionRepo(d.TxDB())
	}
	return d.bindingSessionRepo
}

func (d *diContainer) DeviceSessionRepo() *repo.DeviceSessionRepo {
	if d.deviceSessionRepo == nil {
		d.deviceSessionRepo = repo.NewDeviceSessionRepo(d.TxDB())
	}
	return d.deviceSessionRepo
}

func (d *diContainer) DispatchRepo() *repo.DispatchRepo {
	if d.dispatchRepo == nil {
		d.dispatchRepo = repo.NewDispatchRepo(d.TxDB())
	}
	return d.dispatchRepo
}

func (d *diContainer) DispatchTaskRepo() *repo.DispatchTaskRepo {
	if d.dispatchTaskRepo == nil {
		d.dispatchTaskRepo = repo.NewDispatchTaskRepo(d.TxDB())
	}
	return d.dispatchTaskRepo
}

func (d *diContainer) InstanceRepo() *repo.InstanceRepo {
	if d.instanceRepo == nil {
		d.instanceRepo = repo.NewInstanceRepo(d.TxDB())
	}
	return d.instanceRepo
}

func (d *diContainer) WebhookRepo() *repo.WebhookRepo {
	if d.webhookRepo == nil {
		d.webhookRepo = repo.NewWebhookRepo(d.TxDB())
	}
	return d.webhookRepo
}

func (d *diContainer) WebhookDeliveryRepo() *repo.WebhookDeliveryRepo {
	if d.webhookDeliveryRepo == nil {
		d.webhookDeliveryRepo = repo.NewWebhookDeliveryRepo(d.TxDB())
	}
	return d.webhookDeliveryRepo
}

// ── Фоновые циклы ────────────────────────────────────────────────────────────

func (d *diContainer) InstanceHeartbeat() *postgres.InstanceHeartbeat {
	if d.instanceHeartbeat == nil {
		d.instanceHeartbeat = postgres.NewInstanceHeartbeat(
			d.InstanceRepo(), d.Config().App.InstanceID, d.Logger())
		closer.Add("instance-heartbeat", d.instanceHeartbeat.Close)
	}
	return d.instanceHeartbeat
}

func (d *diContainer) WebhookWorker() *webhook.Worker {
	if d.webhookWorker == nil {
		d.webhookWorker = webhook.NewWorker(
			d.WebhookDeliveryRepo(), d.WebhookClient(), d.Config().Webhook.SigningKey, d.Logger())
		closer.Add("webhook-worker", d.webhookWorker.Close)
	}
	return d.webhookWorker
}

// Конвейер распределения без обратных связей: SmsService ставит задачу → DispatchWorker
// исполняет проход (DispatchService) → тот оставляет заявку в DeliveryQueue → её воркеры
// пишут в сокет (DeliveryService). Поэтому оба пула стартуют сразу при создании.
//
// closer — LIFO, и порядок регистрации здесь значим: исполнитель прохода собирается ДО
// воркера, значит очередь доставки регистрируется раньше и останавливается позже — проход,
// доделываемый при остановке, ещё успевает оставить заявку. Оба регистрируются после БД
// (DB() вызывается раньше) и до HTTP-сервера: сначала перестают приходить триггеры, потом
// останавливаются воркеры, и только потом закрывается пул соединений.
func (d *diContainer) DispatchWorker() *dispatch.Worker {
	if d.dispatchWorker == nil {
		runner := d.DispatchService()
		d.dispatchWorker = dispatch.NewWorker(d.DispatchTaskRepo(), runner, d.Logger())
		closer.Add("dispatch-worker", d.dispatchWorker.Close)
	}
	return d.dispatchWorker
}

func (d *diContainer) DeliveryQueue() *dispatch.DeliveryQueue {
	if d.deliveryQueue == nil {
		d.deliveryQueue = dispatch.NewDeliveryQueue(d.DeliveryService().DeliverToDevice, d.Logger())
		metrics.GaugeFunc("sms_gateway_delivery_queue_length",
			"Устройства, ждущие воркера очереди доставки на этом инстансе.",
			func() float64 { return float64(d.deliveryQueue.Len()) })
		closer.Add("delivery-queue", d.deliveryQueue.Close)
	}
	return d.deliveryQueue
}

// ── Сигналы устройствам ──────────────────────────────────────────────────────

func (d *diContainer) SignalPublisher() *postgres.SignalPublisher {
	if d.signalPublisher == nil {
		d.signalPublisher = postgres.NewSignalPublisher(d.DB())
	}
	return d.signalPublisher
}

func (d *diContainer) SignalListener() *signal.Listener {
	if d.signalListener == nil {
		router := signal.NewRouter(signal.RouterDeps{
			Hub:        d.WsController(),
			Sender:     d.WsSender(),
			Deliveries: d.DispatchService(),
			Devices:    d.DeviceService(),
			Log:        d.Logger(),
		})
		d.signalListener = signal.NewListener(
			postgres.DSN(d.Config().DB), postgres.SignalChannel, router, d.Logger())

		ctx, cancel := context.WithCancel(context.Background())
		go d.signalListener.Run(ctx)
		closer.Add("signal-listener", func(_ context.Context) error {
			cancel()
			return nil
		})
	}
	return d.signalListener
}

// ── События пользователя ─────────────────────────────────────────────────────

func (d *diContainer) UserEventPublisher() *postgres.UserEventPublisher {
	if d.userEventPublisher == nil {
		d.userEventPublisher = postgres.NewUserEventPublisher(d.DB())
	}
	return d.userEventPublisher
}

func (d *diContainer) EventBus() *controller.EventBus {
	if d.eventBus == nil {
		d.eventBus = controller.NewEventBus()
	}
	return d.eventBus
}

func (d *diContainer) UserEventListener() *signal.Listener {
	if d.userEventListener == nil {
		router := userevent.NewRouter(d.EventBus(), d.Logger())
		d.userEventListener = signal.NewListener(
			postgres.DSN(d.Config().DB), postgres.UserEventChannel, router, d.Logger())

		ctx, cancel := context.WithCancel(context.Background())
		go d.userEventListener.Run(ctx)
		closer.Add("user-event-listener", func(_ context.Context) error {
			cancel()
			return nil
		})
	}
	return d.userEventListener
}

// ── Постановка вебхуков в очередь ────────────────────────────────────────────

func (d *diContainer) WebhookEnqueuer() *postgres.WebhookEnqueuer {
	if d.webhookEnqueuer == nil {
		d.webhookEnqueuer = postgres.NewWebhookEnqueuer(d.TxDB())
	}
	return d.webhookEnqueuer
}

// ── Сервисы ──────────────────────────────────────────────────────────────────

func (d *diContainer) AuthService() *service.AuthService {
	if d.authService == nil {
		d.authService = service.NewAuthService(
			d.UserRepo(),
			d.OtpRepo(),
			d.SessionRepo(),
			d.EmailSender(),
			d.Logger(),
		)
	}
	return d.authService
}

func (d *diContainer) SmsService() *service.SmsService {
	if d.smsService == nil {
		d.smsService = service.NewSmsService(
			d.TxManager(),
			d.SmsRepo(),
			d.WsSender(),
			d.SimRepo(),
			d.DeviceRepo(),
			d.UserEventPublisher(),
			d.WebhookEnqueuer(),
			d.DispatchWorker(),
			d.Logger())
	}
	return d.smsService
}

func (d *diContainer) DispatchService() *service.DispatchService {
	if d.dispatchService == nil {
		d.dispatchService = service.NewDispatchService(
			d.TxManager(),
			d.DispatchRepo(),
			d.WsController(),
			d.SignalPublisher(),
			d.DeliveryQueue(),
			d.Logger())
	}
	return d.dispatchService
}

func (d *diContainer) DeliveryService() *service.DeliveryService {
	if d.deliveryService == nil {
		d.deliveryService = service.NewDeliveryService(
			d.SmsRepo(),
			d.WsController(),
			d.WsSender(),
			d.Logger())
	}
	return d.deliveryService
}

func (d *diContainer) ApiKeyService() *service.ApiKeyService {
	if d.apiKeyService == nil {
		d.apiKeyService = service.NewApiKeyService(
			d.ApiKeyRepo(),
			d.Logger(),
		)
	}
	return d.apiKeyService
}

func (d *diContainer) DeviceService() *service.DeviceService {
	if d.deviceService == nil {
		d.deviceService = service.NewDeviceService(service.DeviceDeps{
			DeviceRepo:  d.DeviceRepo(),
			BindingRepo: d.BindingSessionRepo(),
			SimRepo:     d.SimRepo(),
			SmsRepo:     d.SmsRepo(),
			Signals:     d.SignalPublisher(),
			Notifier:    d.WsSender(),
			SessionRepo: d.DeviceSessionRepo(),
			UserRepo:    d.UserRepo(),
			Locator:     d.WsController(),
			Events:      d.UserEventPublisher(),
			Webhooks:    d.WebhookEnqueuer(),
			InstanceID:  d.Config().App.InstanceID,
			PanelURL:    d.Config().HTTP.PanelURL,
			Version:     d.Config().App.Version,
			Log:         d.Logger(),
		})
	}
	return d.deviceService
}

func (d *diContainer) StatsService() *service.StatsService {
	if d.statsService == nil {
		d.statsService = service.NewStatsService(
			d.SmsRepo(),
			d.DeviceRepo(),
		)
	}
	return d.statsService
}

func (d *diContainer) UserService() *service.UserService {
	if d.userService == nil {
		d.userService = service.NewUserService(
			d.UserRepo(),
			d.Logger(),
		)
	}
	return d.userService
}

func (d *diContainer) WebhookService() *service.WebhookService {
	if d.webhookService == nil {
		d.webhookService = service.NewWebhookService(
			d.WebhookRepo(),
			d.WebhookClient(),
			d.Config().Webhook.SigningKey,
			d.Logger(),
		)
	}
	return d.webhookService
}

// ── Исходящие клиенты ────────────────────────────────────────────────────────

// WebhookClient один на верификацию и доставку: гард и таймауты у них общие,
// а держать два клиента с одинаковой настройкой значит однажды поправить один.
func (d *diContainer) WebhookClient() *nethttp.Client {
	if d.webhookClient == nil {
		d.webhookClient = webhook.NewClient(d.Config().Webhook.AllowPrivateNetworks)
	}
	return d.webhookClient
}

// ── WebSocket ────────────────────────────────────────────────────────────────

func (d *diContainer) WsController() *controller.Ws {
	if d.wsController == nil {
		d.wsController = controller.NewWs(d.Logger())
		metrics.GaugeFunc("sms_gateway_ws_connections",
			"Открытые WS-соединения устройств на этом инстансе.",
			func() float64 { return float64(d.wsController.Count()) })
	}
	return d.wsController
}

func (d *diContainer) WsSender() *sender.Ws {
	if d.wsSender == nil {
		d.wsSender = sender.NewWs(d.WsController(), d.Logger())
	}
	return d.wsSender
}

func (d *diContainer) WsRouter() *ws.Router {
	if d.wsRouter == nil {
		d.wsRouter = ws.NewRouter(d.WsController(), d.DeviceService(), d.SmsService(), d.Logger())
	}
	return d.wsRouter
}

func (d *diContainer) WsHandler() *handler.WsHandler {
	if d.wsHandler == nil {
		d.WsRouter()          // побочный эффект: регистрирует обработчики событий в WsController.On(...)
		d.SignalListener()    // побочный эффект: запускает LISTEN на device_signal и его переподключение
		d.UserEventListener() // побочный эффект: запускает LISTEN на user_event и его переподключение
		d.InstanceHeartbeat() // побочный эффект: запускает периодическую отметку живости
		d.WebhookWorker()     // побочный эффект: запускает цикл доставки вебхуков
		d.wsHandler = handler.NewWsHandler(
			d.DeviceService(),
			d.SmsService(),
			d.WsController(),
			d.Config(),
			d.Logger(),
		)
	}
	return d.wsHandler
}

// Tracing — экспорт трейсов в Tempo; без OTEL_EXPORTER_OTLP_ENDPOINT только ставит формат
// распространения. Ошибка настройки не роняет процесс: без трейсов сервис работает как раньше.
func (d *diContainer) Tracing() {
	if d.tracingStarted {
		return
	}
	d.tracingStarted = true
	shutdown, err := telemetry.InitTracing(context.Background(),
		d.Config().Observability.TracesEndpoint, d.Config().App.InstanceID)
	if err != nil {
		d.Logger().Warn("tracing disabled", zap.Error(err))
		return
	}
	closer.Add("tracing", shutdown)
}

// MetricsServer — /metrics на внутреннем порту; без METRICS_PORT не поднимается.
// Регистрируется в closer раньше HTTP-сервера и останавливается позже него: Prometheus
// успевает снять последние значения.
func (d *diContainer) MetricsServer() {
	port := d.Config().Observability.MetricsPort
	if d.metricsStarted || port == "" {
		return
	}
	d.metricsStarted = true
	closer.Add("metrics-server", metrics.Serve(port, d.Logger()))
}

// ── HTTP-роутер ──────────────────────────────────────────────────────────────

func (d *diContainer) Router() *http.Router {
	if d.router == nil {
		d.Tracing()       // побочный эффект: включает экспорт трейсов
		d.MetricsServer() // побочный эффект: поднимает /metrics
		// Строки доступа — в формате основного логгера. В консольном режиме остаётся
		// текстовый gin.Logger: его строки разбирает perf/server_stats.py.
		accessLog := gin.Logger()
		if d.Config().Observability.LogFormat == "json" {
			accessLog = middleware.AccessLog(d.Logger())
		}
		r := http.NewRouter(
			d.Config().HTTP.AllowedOrigins,
			d.Config().HTTP.TrustedProxies,
			accessLog,
			middleware.IPRateLimit(
				d.Config().RateLimit.IPRPS,
				d.Config().RateLimit.IPBurst,
			),
			middleware.IPRateLimit(
				d.Config().RateLimit.AuthRPS,
				d.Config().RateLimit.AuthBurst,
			),
			middleware.UserRateLimit(
				d.Config().RateLimit.UserRPS,
				d.Config().RateLimit.UserBurst,
			),
			middleware.ApiKeyAuth(
				d.ApiKeyService(),
				d.Logger(),
			),
			middleware.SessionAuth(
				d.AuthService(),
				d.Logger(),
			),
			middleware.DeviceTokenAuth(
				d.DeviceService(),
				d.Logger(),
			),
			middleware.DeviceIDScope(),
			d.AuthHandler(),
			d.SmsHandler(),
			d.ApiKeyHandler(),
			d.WebhookHandler(),
			d.DeviceHandler(),
			d.StatsHandler(),
			d.WsHandler(),
			d.ConnectHandler(),
			d.UserHandler(),
			d.EventsHandler(),
		)
		closer.Add("http-server", r.Stop)
		closer.Add("ws-connections", func(ctx context.Context) error {
			for _, c := range d.WsController().CloseAll() {
				if _, err := d.DeviceService().Disconnect(ctx, c.DeviceID, c.ConnID, c.UserID); err != nil {
					d.Logger().Warn("set device offline on shutdown failed",
						zap.String("device_id", c.DeviceID.String()), zap.Error(err))
				}
			}
			return nil
		})
		d.router = r
	}
	return d.router
}

// ── HTTP-хендлеры ────────────────────────────────────────────────────────────

func (d *diContainer) AuthHandler() *handler.AuthHandler {
	if d.authHandler == nil {
		d.authHandler = handler.NewAuthHandler(
			d.AuthService(),
			d.Logger(),
		)
	}
	return d.authHandler
}

func (d *diContainer) SmsHandler() *handler.SmsHandler {
	if d.smsHandler == nil {
		d.smsHandler = handler.NewSmsHandler(
			d.SmsService(),
			d.DeviceService(),
			d.Logger(),
		)
	}
	return d.smsHandler
}

func (d *diContainer) ApiKeyHandler() *handler.ApiKeyHandler {
	if d.apiKeyHandler == nil {
		d.apiKeyHandler = handler.NewApiKeyHandler(
			d.ApiKeyService(),
			d.Logger())
	}
	return d.apiKeyHandler
}

func (d *diContainer) WebhookHandler() *handler.WebhookHandler {
	if d.webhookHandler == nil {
		d.webhookHandler = handler.NewWebhookHandler(d.WebhookService(), d.Logger())
	}
	return d.webhookHandler
}

func (d *diContainer) DeviceHandler() *handler.DevicesHandler {
	if d.deviceHandler == nil {
		d.deviceHandler = handler.NewDevicesHandler(
			d.DeviceService(),
			d.SignalPublisher(),
			d.SmsService(),
			d.Config().HTTP.ApiURL,
			d.Logger(),
		)
	}
	return d.deviceHandler
}

func (d *diContainer) StatsHandler() *handler.StatsHandler {
	if d.statsHandler == nil {
		d.statsHandler = handler.NewStatsHandler(
			d.StatsService(),
			d.Logger(),
		)
	}
	return d.statsHandler
}

func (d *diContainer) ConnectHandler() *handler.ConnectHandler {
	if d.connectHandler == nil {
		d.connectHandler = handler.NewConnectHandler(
			d.DeviceService(),
			d.SmsService(),
			d.Config().HTTP.ApiURL,
			d.Logger(),
		)
	}
	return d.connectHandler
}

func (d *diContainer) UserHandler() *handler.UserHandler {
	if d.userHandler == nil {
		d.userHandler = handler.NewUserHandler(
			d.UserService(),
			d.Logger(),
		)
	}
	return d.userHandler
}

func (d *diContainer) EventsHandler() *handler.EventsHandler {
	if d.eventsHandler == nil {
		d.eventsHandler = handler.NewEventsHandler(d.EventBus(), d.Logger())
	}
	return d.eventsHandler
}

// ── Отправители ──────────────────────────────────────────────────────────────

func (d *diContainer) EmailSender() *sender.Email {
	if d.emailSender == nil {
		d.emailSender = sender.NewEmail(
			d.Config().SMTP,
			d.Logger(),
			d.Config().App.Debug,
		)
		closer.Add("email-sender", func(_ context.Context) error {
			d.emailSender.Close()
			return nil
		})
	}
	return d.emailSender
}
