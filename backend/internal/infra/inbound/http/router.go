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
	authHandler *handler.AuthHandler,
	smsHandler *handler.SmsHandler,
	apiKeyHandler *handler.ApiKeyHandler,
	devicesHandler *handler.DevicesHandler,
	wsHandler *ws.Handler,
) *Router {
	g := gin.Default()

	if cfg.CORSOrigins != "" {
		origins := strings.Split(cfg.CORSOrigins, ",")
		g.Use(cors.New(cors.Config{
			AllowOrigins:     origins,
			AllowMethods:     []string{"GET", "POST", "PATCH", "DELETE", "OPTIONS"},
			AllowHeaders:     []string{"Content-Type", "X-Api-Key"},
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
		smsGroup.POST("/get", smsHandler.Get)
		smsGroup.POST("", smsHandler.List)
		smsGroup.PATCH("/:id/status", smsHandler.UpdateStatus)
		smsGroup.DELETE("/del", smsHandler.Delete)
	}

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
		deviceGroup.POST("/get", devicesHandler.GetDevice)
		deviceGroup.POST("/edit", devicesHandler.EditDevice)
		deviceGroup.POST("/del", devicesHandler.DeleteDevice)
	}

	bindingGroup := g.Group("/devices")
	bindingGroup.Use(sessionAuthMiddleware)
	bindingGroup.POST("/binding-code", devicesHandler.GenerateBindingCode)

	g.GET("/ws", wsHandler.ServeWS)

	return &Router{
		srv: &http.Server{Handler: g},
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
