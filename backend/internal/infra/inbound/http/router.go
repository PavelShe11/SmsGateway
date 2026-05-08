package http

import (
	"context"
	"net/http"
	"strings"

	_ "github.com/PavelShe11/SmsGateway/backend/docs"
	"github.com/PavelShe11/SmsGateway/backend/internal/config"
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
	cfg config.HTTPConfig,
	authMiddleware gin.HandlerFunc,
	sessionAuthMiddleware gin.HandlerFunc,
	deviceTokenMiddleware gin.HandlerFunc,
	authHandler *handler.AuthHandler,
	smsHandler *handler.SmsHandler,
	apiKeyHandler *handler.ApiKeyHandler,
	devicesHandler *handler.DevicesHandler,
	statsHandler *handler.StatsHandler,
	wsHandler *ws.Handler,
) *Router {
	g := gin.Default()

	if cfg.CORSOrigins != "" {
		origins := strings.Split(cfg.CORSOrigins, ",")
		g.Use(cors.New(cors.Config{
			AllowOrigins:     origins,
			AllowMethods:     []string{"GET", "POST", "PATCH", "DELETE", "OPTIONS"},
			AllowHeaders:     []string{"Content-Type", "X-Api-Key", "X-Device-Token"},
			AllowCredentials: true,
		}))
	}

	g.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))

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

	// POST /sms/receive — только device token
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
		deviceGroup.GET("/:device_id", devicesHandler.GetDevice)
		deviceGroup.PATCH("/:device_id", devicesHandler.EditDevice)
		deviceGroup.DELETE("/:device_id", devicesHandler.DeleteDevice)
	}

	g.POST("/devices/bind", devicesHandler.Bind)

	bindingGroup := g.Group("/devices")
	bindingGroup.Use(sessionAuthMiddleware)
	{
		bindingGroup.POST("/generate-binding-code", devicesHandler.GenerateBindingCode)
		bindingGroup.POST("/:device_id/restart", devicesHandler.RestartDevice)
	}

	g.GET("/stats", authMiddleware, statsHandler.Get)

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
