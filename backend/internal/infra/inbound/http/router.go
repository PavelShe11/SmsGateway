package http

import (
	"context"
	"net/http"

	_ "github.com/PavelShe11/SmsGateway/backend/docs"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/inbound/http/handler"
	ws "github.com/PavelShe11/SmsGateway/backend/internal/infra/inbound/ws"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

type Router struct {
	srv *http.Server
}

func NewRouter(
	allowedOrigins []string,
	authMiddleware gin.HandlerFunc,
	sessionAuthMiddleware gin.HandlerFunc,
	deviceTokenMiddleware gin.HandlerFunc,
	deviceIDScope gin.HandlerFunc,
	authHandler *handler.AuthHandler,
	smsHandler *handler.SmsHandler,
	apiKeyHandler *handler.ApiKeyHandler,
	devicesHandler *handler.DevicesHandler,
	statsHandler *handler.StatsHandler,
	wsHandler *ws.Handler,
	connectHandler *handler.ConnectHandler,
) *Router {
	g := gin.Default()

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
		AllowCredentials: true,
	}))

	// Swagger UI: 4 документа по способу авторизации.
	// /swagger/all/     — все эндпоинты
	// /swagger/session/ — только sessionAuth
	// /swagger/apikey/  — только apiKeyAuth
	// /swagger/device/  — только deviceToken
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
		auth.POST("/send-code", authHandler.SendCode)
		auth.POST("/verify-code", authHandler.VerifyCode)
		auth.POST("/logout", sessionAuthMiddleware, authHandler.Logout)
	}

	smsGroup := g.Group("/sms")
	smsGroup.Use(authMiddleware)
	{
		smsGroup.POST("/send", smsHandler.Send)
		smsGroup.GET("/:sms_id", smsHandler.Get)
		smsGroup.GET("", smsHandler.List)
		smsGroup.DELETE("/:sms_id", smsHandler.Delete)
	}

	g.PATCH("/sms/:sms_id", deviceOrUserAuth(deviceTokenMiddleware, authMiddleware), smsHandler.UpdateStatus)

	g.POST("/sms/receive", deviceTokenMiddleware, smsHandler.Receive)

	apiKeysGroup := g.Group("/api-keys")
	apiKeysGroup.Use(sessionAuthMiddleware)
	{
		apiKeysGroup.GET("", apiKeyHandler.List)
		apiKeysGroup.POST("", apiKeyHandler.Create)
		apiKeysGroup.PATCH("/:id", apiKeyHandler.ToggleStatus)
		apiKeysGroup.DELETE("/:id", apiKeyHandler.Delete)
	}

	deviceGroup := g.Group("/devices")
	deviceGroup.Use(authMiddleware)
	{
		deviceGroup.GET("", devicesHandler.GetAllDevices)
		deviceGroup.GET("/:device_id", deviceIDScope, devicesHandler.GetDevice)
		deviceGroup.PATCH("/:device_id", deviceIDScope, devicesHandler.EditDevice)
	}

	g.DELETE("/devices/:device_id", deviceOrUserAuth(deviceTokenMiddleware, authMiddleware), deviceIDScope, devicesHandler.DeleteDevice)

	bindingGroup := g.Group("/devices")
	bindingGroup.Use(sessionAuthMiddleware)
	{
		bindingGroup.POST("/connect-link", devicesHandler.CreateConnectLink)
		bindingGroup.POST("/:device_id/restart", deviceIDScope, devicesHandler.RestartDevice)
	}

	g.GET("/stats", authMiddleware, statsHandler.Get)

	g.GET("/connect/:id", connectHandler.Handle)

	g.GET("/ws", wsHandler.ServeWS)

	return &Router{
		srv: &http.Server{Handler: g},
	}
}

// deviceOrUserAuth пробует device token auth, затем fallback на user auth.
func deviceOrUserAuth(deviceTokenMW, userMW gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetHeader("X-Device-Token") != "" {
			deviceTokenMW(c)
		} else {
			userMW(c)
		}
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
