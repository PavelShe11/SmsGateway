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

func NewRouter(
	authSvc middleware.SessionValidator,
	authHandler *handler.AuthHandler,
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
