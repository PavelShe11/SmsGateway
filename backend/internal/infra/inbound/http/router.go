package http

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	_ "github.com/PavelShe11/SmsGateway/backend/docs"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/inbound/http/handler"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/inbound/http/middleware"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
)

type Router struct {
	srv *http.Server
}

func NewRouter(
	allowedOrigins []string,
	// trustedProxies — прокси, чьему X-Forwarded-For верим при определении IP клиента.
	trustedProxies []string,
	accessLog gin.HandlerFunc,
	ipRateLimitMiddleware gin.HandlerFunc,
	// authRateLimitMiddleware — строгий IP-лимит на маршруты без учётных данных. Один
	// экземпляр на все три: корзина IP общая для отправки кода, проверки и привязки.
	authRateLimitMiddleware gin.HandlerFunc,
	userRateLimitMiddleware gin.HandlerFunc,
	apiKeyAuthMiddleware gin.HandlerFunc,
	sessionAuthMiddleware gin.HandlerFunc,
	deviceTokenMiddleware gin.HandlerFunc,
	deviceIDScope gin.HandlerFunc,
	authHandler *handler.AuthHandler,
	smsHandler *handler.SmsHandler,
	apiKeyHandler *handler.ApiKeyHandler,
	webhookHandler *handler.WebhookHandler,
	devicesHandler *handler.DevicesHandler,
	statsHandler *handler.StatsHandler,
	wsHandler *handler.WsHandler,
	connectHandler *handler.ConnectHandler,
	userHandler *handler.UserHandler,
	eventsHandler *handler.EventsHandler,
) *Router {
	// gin.New вместо gin.Default: строку доступа выбирает di (accessLog), Recovery — тот же.
	g := gin.New()
	if err := g.SetTrustedProxies(trustedProxies); err != nil {
		panic(fmt.Errorf("TRUSTED_PROXIES: %w", err)) // опечатка в env: падаем на старте, а не молча теряем IP-лимит
	}
	// otelgin — первым: спан запроса накрывает всё остальное, а строка доступа уже видит его trace_id.
	g.Use(
		otelgin.Middleware("sms-gateway-service", otelgin.WithGinFilter(traced)),
		middleware.TraceHeader(), accessLog, middleware.Metrics(), gin.Recovery(),
	)
	g.Use(ipRateLimitMiddleware)

	allowed := make(map[string]struct{}, len(allowedOrigins))
	for _, o := range allowedOrigins {
		allowed[o] = struct{}{}
	}

	g.Use(cors.New(cors.Config{
		AllowOriginFunc: func(origin string) bool {
			_, ok := allowed[origin]
			return ok
		},
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization", "X-Api-Key"},
		ExposeHeaders:    []string{"X-Trace-Id"},
		AllowCredentials: true,
	}))

	g.GET("/swagger/all/*any", ginSwagger.WrapHandler(swaggerFiles.Handler, ginSwagger.URL("../doc-all.json")))
	g.GET("/swagger/session/*any", ginSwagger.WrapHandler(swaggerFiles.Handler, ginSwagger.URL("../doc-session.json")))
	g.GET("/swagger/apikey/*any", ginSwagger.WrapHandler(swaggerFiles.Handler, ginSwagger.URL("../doc-apikey.json")))
	g.GET("/swagger/device/*any", ginSwagger.WrapHandler(swaggerFiles.Handler, ginSwagger.URL("../doc-device.json")))

	g.GET("/swagger/doc-all.json", swaggerFilteredSpec(""))
	g.GET("/swagger/doc-session.json", swaggerFilteredSpec("sessionAuth"))
	g.GET("/swagger/doc-apikey.json", swaggerFilteredSpec("apiKeyAuth"))
	g.GET("/swagger/doc-device.json", swaggerFilteredSpec("deviceToken"))

	g.GET("/swagger", func(c *gin.Context) {
		// Traefik стрипает /api/, поэтому редиректим с учётом внешнего префикса.
		prefix := c.GetHeader("X-Forwarded-Prefix")
		c.Redirect(http.StatusMovedPermanently, prefix+"/swagger/all/index.html")
	})

	g.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	auth := g.Group("/auth")
	{
		auth.POST("/send-code", authRateLimitMiddleware, authHandler.SendCode)
		auth.POST("/verify-code", authRateLimitMiddleware, authHandler.VerifyCode)
		auth.POST("/logout", sessionAuthMiddleware, userRateLimitMiddleware, authHandler.Logout)
	}

	smsGroup := g.Group("/sms")
	smsGroup.Use(apiKeyAuthMiddleware, sessionAuthMiddleware, userRateLimitMiddleware)
	{
		smsGroup.POST("/send", smsHandler.Send)
		smsGroup.GET("/:sms_id", smsHandler.Get)
		smsGroup.GET("", smsHandler.List)
		smsGroup.GET("/counters", smsHandler.Counters)
		smsGroup.DELETE("/:sms_id", smsHandler.Delete)
	}

	g.PATCH("/sms/:sms_id", apiKeyAuthMiddleware, sessionAuthMiddleware, userRateLimitMiddleware, smsHandler.UpdateStatus)

	g.POST("/sms/receive", deviceTokenMiddleware, smsHandler.Receive)

	g.POST("/sms/statuses", deviceTokenMiddleware, userRateLimitMiddleware, smsHandler.UpdateStatuses)

	apiKeysGroup := g.Group("/api-keys")
	apiKeysGroup.Use(sessionAuthMiddleware, userRateLimitMiddleware)
	{
		apiKeysGroup.GET("", apiKeyHandler.List)
		apiKeysGroup.POST("", apiKeyHandler.Create)
		apiKeysGroup.PATCH("/:id", apiKeyHandler.ToggleStatus)
		apiKeysGroup.DELETE("/:id", apiKeyHandler.Delete)
	}

	// Только sessionAuth, как у /api-keys: управлять вебхуками по API-ключу
	// нельзя, ровно как ключом нельзя создать ключ.
	webhooksGroup := g.Group("/webhooks")
	webhooksGroup.Use(sessionAuthMiddleware, userRateLimitMiddleware)
	{
		webhooksGroup.GET("", webhookHandler.List)
		webhooksGroup.POST("", webhookHandler.Create)
		webhooksGroup.POST("/credentials", webhookHandler.Credentials)
		webhooksGroup.POST("/verify", webhookHandler.Verify)
		webhooksGroup.PUT("/:id/events", webhookHandler.UpdateEvents)
		webhooksGroup.PATCH("/:id", webhookHandler.ToggleStatus)
		webhooksGroup.DELETE("/:id", webhookHandler.Delete)
	}

	deviceGroup := g.Group("/devices")
	deviceGroup.Use(apiKeyAuthMiddleware, sessionAuthMiddleware, userRateLimitMiddleware)
	{
		deviceGroup.GET("", devicesHandler.GetAllDevices)
		deviceGroup.GET("/:device_id", deviceIDScope, devicesHandler.GetDevice)
		deviceGroup.PATCH("/:device_id", deviceIDScope, devicesHandler.EditDevice)
	}

	g.POST("/devices/:device_id/unbind", deviceTokenMiddleware, apiKeyAuthMiddleware, sessionAuthMiddleware, userRateLimitMiddleware, deviceIDScope, devicesHandler.UnbindDevice)

	bindingGroup := g.Group("/devices")
	bindingGroup.Use(sessionAuthMiddleware, userRateLimitMiddleware)
	{
		bindingGroup.POST("/connect-link", devicesHandler.CreateConnectLink)
		bindingGroup.GET("/connect-link/:session_id", devicesHandler.GetConnectLinkStatus)
		bindingGroup.POST("/:device_id/reconnect", deviceIDScope, devicesHandler.ReconnectDevice)
	}

	usersGroup := g.Group("/users")
	usersGroup.Use(apiKeyAuthMiddleware, sessionAuthMiddleware, userRateLimitMiddleware)
	{
		usersGroup.GET("/me/settings", userHandler.GetSettings)
		usersGroup.PATCH("/me/unbind-strategy", userHandler.UpdateUnbindStrategy)
		usersGroup.PATCH("/me/balancer-strategy", userHandler.UpdateBalancerStrategy)
		usersGroup.PATCH("/me/device-defaults", userHandler.UpdateDeviceDefaults)
		usersGroup.PATCH("/me/hold-degrade-to-reassign", userHandler.UpdateHoldDegradeToReassign)
	}

	// Части дашборда панели. Форма ответа меняется вместе с дашбордом, поэтому только сессия.
	dashboardGroup := g.Group("/dashboard")
	dashboardGroup.Use(sessionAuthMiddleware, userRateLimitMiddleware)
	{
		dashboardGroup.GET("/counters/outgoing", statsHandler.OutgoingCounters)
		dashboardGroup.GET("/counters/incoming", statsHandler.IncomingCounters)
		dashboardGroup.GET("/devices", statsHandler.Devices)
	}

	// userRateLimit сюда не вешаем: лимит в rps не имеет смысла для соединения,
	// которое открывается один раз и висит минутами. Глобальный IP-лимит остаётся —
	// открытие стрима это один запрос, в burst он укладывается с запасом.
	// deviceToken/apiKey не нужны: EventSource умеет отправлять только cookie.
	g.GET("/events", sessionAuthMiddleware, eventsHandler.Stream)

	g.POST("/connect/:id", authRateLimitMiddleware, connectHandler.Handle)

	g.GET("/ws", deviceTokenMiddleware, wsHandler.ServeWS)

	return &Router{
		// Таймауты обязательны: без них клиент, открывший соединение и замолчавший,
		// держит горутину до перезапуска процесса (slowloris).
		//
		// Два маршрута живут дольше WriteTimeout и делают это законно:
		//   /ws     — после Hijack при WebSocket-upgrade таймауты http.Server на
		//             соединение не действуют вовсе, сокет держит собственные
		//             дедлайны (controller.writeDeadline).
		//   /events — SSE-стрим снимает дедлайны записи и чтения точечно, через
		//             http.ResponseController, а не отключением их для всех.
		srv: &http.Server{
			Handler:           g,
			ReadHeaderTimeout: 10 * time.Second,
			ReadTimeout:       30 * time.Second,
			WriteTimeout:      30 * time.Second,
			IdleTimeout:       120 * time.Second,
		},
	}
}

func (r *Router) Start(addr string) error {
	r.srv.Addr = addr
	return r.srv.ListenAndServe()
}

func (r *Router) Stop(ctx context.Context) error {
	return r.srv.Shutdown(ctx)
}

func (r *Router) Handler() http.Handler {
	return r.srv.Handler
}

// traced — какие запросы трассировать. /ws и /events живут столько же, сколько
// соединение: такой «спан» ничего не раскладывает. /health Traefik дёргает каждые 10 секунд.
func traced(c *gin.Context) bool {
	p := c.FullPath()
	return p != "/health" && p != "/ws" && p != "/events" && !strings.HasPrefix(p, "/swagger")
}
