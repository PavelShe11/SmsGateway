package http

import (
	"context"
	"net/http"

	_ "github.com/PavelShe11/SmsGateway/backend/docs"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/inbound/http/handler"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/inbound/http/middleware"
	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"go.uber.org/zap"
)

type Router struct {
	srv *http.Server
}

/*
TODO: 1. Вынести сервисы
TODO: 2. В конструктор передавать только то что имеет отньшение к http роутингу
*/

func NewRouter(
	authSvc middleware.SessionValidator,
	apiKeySvc middleware.ApiKeyValidator,
	authHandler *handler.AuthHandler,
	smsHandler *handler.SmsHandler,
	apiKeyHandler *handler.ApiKeyHandler,
	log *zap.Logger,
) *Router {
	g := gin.Default()

	g.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))

	g.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	auth := g.Group("/auth")
	auth.POST("/send-code", authHandler.SendCode)
	auth.POST("/verify-code", authHandler.VerifyCode)
	auth.POST("/logout", middleware.SessionAuth(authSvc, log), authHandler.Logout)

	smsGroup := g.Group("/sms")
	smsGroup.Use(middleware.Auth(authSvc, apiKeySvc, log))
	{
		smsGroup.POST("/send", smsHandler.Send)
		smsGroup.POST("/get", smsHandler.Get)
		smsGroup.POST("", smsHandler.List)
		smsGroup.PATCH("/:id/status", smsHandler.UpdateStatus)
		smsGroup.DELETE("/del", smsHandler.Delete)
	}

	apiKeysGroup := g.Group("/api-keys")
	apiKeysGroup.Use(middleware.SessionAuth(authSvc, log))
	{
		apiKeysGroup.GET("", apiKeyHandler.List)
		apiKeysGroup.POST("", apiKeyHandler.Create)
		apiKeysGroup.PATCH("/:id", apiKeyHandler.ToggleStatus)
		apiKeysGroup.DELETE("/:id", apiKeyHandler.Delete)
	}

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
